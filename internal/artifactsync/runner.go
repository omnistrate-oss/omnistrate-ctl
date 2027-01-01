package artifactsync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/aws-sdk-go-v2/service/ecr/types"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/pkg/errors"
	"oras.land/oras-go/v2"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"
	"oras.land/oras-go/v2/registry/remote/credentials"
	"oras.land/oras-go/v2/registry/remote/errcode"
	"oras.land/oras-go/v2/registry/remote/retry"
)

const (
	helmChartArtifactType     = "helm-chart"
	helmChartContentMediaType = "application/vnd.cncf.helm.chart.content.v1.tar+gzip"
	maxManifestBytes          = 4 << 20
)

// Destination registry kinds, as Omnistrate names them.
const (
	destinationKindPrivateECR       = "private-ecr"
	destinationKindArtifactRegistry = "private-gcp-artifact-registry"
	// artifactRegistryRepositoryPrefix is the single Docker repository that GCP
	// onboarding creates for managed artifacts; images are nested paths in it.
	artifactRegistryRepositoryPrefix = "artifacts-system"
)

var (
	privateECRRegistryPattern = regexp.MustCompile(`^([0-9]{12})\.dkr\.ecr(?:-fips)?\.([a-z0-9-]+)\.amazonaws\.com(?:\.cn)?$`)
	// artifactRegistryPattern matches <location>-docker.pkg.dev/<project> for a
	// regional location and a project ID that is not domain-scoped.
	artifactRegistryPattern = regexp.MustCompile(`^([a-z]+-[a-z]+[0-9]+)-docker\.pkg\.dev/([a-z][a-z0-9-]{4,28}[a-z0-9])$`)
	repositoryNamePattern   = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*(?:/[a-z0-9]+(?:[._-][a-z0-9]+)*)*$`)
	tagPattern              = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)
	sha256DigestPattern     = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
	// Inherited sources that could otherwise outrank the runner's credentials in a hook.
	hookCredentialEnvironmentKeys = []string{
		"AWS_ACCESS_KEY_ID", "AWS_ACCESS_KEY", "AWS_SECRET_ACCESS_KEY", "AWS_SECRET_KEY",
		"AWS_SESSION_TOKEN", "AWS_SECURITY_TOKEN", "AWS_CREDENTIAL_EXPIRATION",
		"AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_ROLE_ARN", "AWS_ROLE_SESSION_NAME",
	}
)

type Options struct {
	AWSProfile string
	Vetter     string
	Signer     string
}

type HookInput struct {
	ArtifactKey    string `json:"artifactKey"`
	SourceRef      string `json:"sourceRef"`
	DestinationRef string `json:"destinationRef"`
	// DestinationDigest is the staged image's digest. For private ECR,
	// DestinationRef names it by a staging tag; for GCP Artifact Registry, by
	// this digest.
	DestinationDigest string `json:"destinationDigest"`
	DestinationRegion string `json:"destinationRegion"`
	// DestinationKind is private-ecr or private-gcp-artifact-registry.
	DestinationKind string `json:"destinationRegistryKind"`
	AWSProfile      string `json:"awsProfile,omitempty"`
}

type ecrAPI interface {
	DescribeRepositories(context.Context, *ecr.DescribeRepositoriesInput, ...func(*ecr.Options)) (*ecr.DescribeRepositoriesOutput, error)
	CreateRepository(context.Context, *ecr.CreateRepositoryInput, ...func(*ecr.Options)) (*ecr.CreateRepositoryOutput, error)
	BatchDeleteImage(context.Context, *ecr.BatchDeleteImageInput, ...func(*ecr.Options)) (*ecr.BatchDeleteImageOutput, error)
}

type runner struct {
	plan model.ManagedArtifactManualCopyPlan
	kind string
	// registryID is the AWS account of a private ECR destination.
	registryID      string
	options         Options
	ecr             ecrAPI
	hookCredentials aws.CredentialsProvider
	openSource      func(copySourceRef string) (oras.ReadOnlyGraphTarget, error)
	openDestination func(repositoryName string) (oras.Target, error)
	warnings        io.Writer
}

type stagedArtifact struct {
	artifact       model.ManagedArtifactManualCopyArtifact
	repositoryName string
	destination    oras.Target
	descriptor     ocispec.Descriptor
	// stagingTag holds a private ECR copy until the hooks pass. Artifact
	// Registry copies are staged untagged and named by digest instead, so no
	// tag deletion, and no permission beyond writer, is needed afterwards.
	stagingTag string
	published  bool
}

func LoadPlan(reader io.Reader) (model.ManagedArtifactManualCopyPlan, error) {
	payload, err := io.ReadAll(reader)
	if err != nil {
		return model.ManagedArtifactManualCopyPlan{}, errors.Wrap(err, "read manual copy plan")
	}
	var sync model.ManagedArtifactSync
	if err = json.Unmarshal(payload, &sync); err == nil && sync.ManualCopyPlan != nil {
		return *sync.ManualCopyPlan, nil
	}
	var plan model.ManagedArtifactManualCopyPlan
	if err = json.Unmarshal(payload, &plan); err != nil {
		return model.ManagedArtifactManualCopyPlan{}, errors.Wrap(err, "decode manual copy plan")
	}
	return plan, nil
}

// Run copies, vets, signs, and publishes every artifact in the plan. Every
// artifact is staged before any hook runs, and final tags are published only
// after both hooks succeed for every artifact.
func Run(ctx context.Context, plan model.ManagedArtifactManualCopyPlan, options Options) error {
	plan, kind, registryID, err := normalizePlan(plan)
	if err != nil {
		return err
	}
	options.AWSProfile = strings.TrimSpace(options.AWSProfile)
	if kind == destinationKindArtifactRegistry {
		return runArtifactRegistry(ctx, plan, options)
	}
	loadOptions := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(plan.DestinationRegion)}
	if options.AWSProfile != "" {
		loadOptions = append(loadOptions, awsconfig.WithSharedConfigProfile(options.AWSProfile))
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, loadOptions...)
	if err != nil {
		return errors.Wrap(err, "load AWS destination credentials")
	}
	ecrClient := ecr.NewFromConfig(cfg)
	destinationAuth, err := destinationAuthClient(ctx, ecrClient, plan.DestinationRegistry)
	if err != nil {
		return err
	}
	r := &runner{
		plan:            plan,
		kind:            kind,
		registryID:      registryID,
		options:         options,
		ecr:             ecrClient,
		warnings:        os.Stderr,
		openSource:      openRemoteSource(dockerAuthClient()),
		openDestination: openRemoteDestination(plan.DestinationRegistry, destinationAuth),
	}
	if options.AWSProfile != "" {
		// A programmatic profile outranks inherited AWS_ACCESS_KEY_ID in the SDK,
		// while hooks resolving AWS_PROFILE prefer those keys. Hand hooks the
		// runner's resolved credentials so both act as the same identity,
		// including profiles that use credential_source=Environment.
		r.hookCredentials = cfg.Credentials
	}
	return r.run(ctx)
}

// runArtifactRegistry copies into a GCP Artifact Registry destination. It
// authenticates with the operator's Docker credentials, as configured by
// `gcloud auth configure-docker <location>-docker.pkg.dev`, and creates no
// repositories: onboarding creates the artifacts-system repository.
func runArtifactRegistry(ctx context.Context, plan model.ManagedArtifactManualCopyPlan, options Options) error {
	if options.AWSProfile != "" {
		return errors.New("--aws-profile applies only to private ECR destinations; Artifact Registry uses your Docker credentials (gcloud auth configure-docker)")
	}
	store, err := credentials.NewStoreFromDocker(credentials.StoreOptions{})
	if err != nil {
		return errors.Wrap(err, "load Docker credentials for the Artifact Registry destination")
	}
	destinationAuth := &auth.Client{Client: retry.DefaultClient, Cache: auth.NewCache(), Credential: credentials.Credential(store)}
	r := &runner{
		plan:            plan,
		kind:            destinationKindArtifactRegistry,
		options:         options,
		warnings:        os.Stderr,
		openSource:      openRemoteSource(dockerAuthClient()),
		openDestination: openRemoteDestination(plan.DestinationRegistry, destinationAuth),
	}
	return withArtifactRegistryAuthHint(r.run(ctx), plan.DestinationRegistry)
}

// withArtifactRegistryAuthHint explains how to fix an Artifact Registry
// authentication or permission failure.
func withArtifactRegistryAuthHint(err error, destinationRegistry string) error {
	var response *errcode.ErrorResponse
	if !errors.As(err, &response) || (response.StatusCode != http.StatusUnauthorized && response.StatusCode != http.StatusForbidden) {
		return err
	}
	host, _, _ := strings.Cut(destinationRegistry, "/")
	return errors.Wrapf(err, "Artifact Registry denied access; run 'gcloud auth configure-docker %s' as an identity with roles/artifactregistry.writer on the %s repository", host, artifactRegistryRepositoryPrefix)
}

func openRemoteSource(client *auth.Client) func(copySourceRef string) (oras.ReadOnlyGraphTarget, error) {
	return func(copySourceRef string) (oras.ReadOnlyGraphTarget, error) {
		reference, err := registry.ParseReference(strings.TrimPrefix(copySourceRef, "oci://"))
		if err != nil {
			return nil, errors.Wrap(err, "parse copy source reference")
		}
		source, err := remote.NewRepository(reference.Registry + "/" + reference.Repository)
		if err != nil {
			return nil, errors.Wrap(err, "open source repository")
		}
		source.Client = client
		return source, nil
	}
}

func openRemoteDestination(destinationRegistry string, client *auth.Client) func(repositoryName string) (oras.Target, error) {
	return func(repositoryName string) (oras.Target, error) {
		destination, err := remote.NewRepository(destinationRegistry + "/" + repositoryName)
		if err != nil {
			return nil, errors.Wrap(err, "open destination repository")
		}
		destination.Client = client
		return destination, nil
	}
}

func ValidatePlan(plan model.ManagedArtifactManualCopyPlan) error {
	_, _, _, err := normalizePlan(plan)
	return err
}

// normalizePlan validates a plan and returns its destination kind and, for
// private ECR, the destination AWS account.
func normalizePlan(plan model.ManagedArtifactManualCopyPlan) (model.ManagedArtifactManualCopyPlan, string, string, error) {
	plan.DestinationRegistry = strings.TrimRight(strings.TrimSpace(plan.DestinationRegistry), "/")
	plan.DestinationRegion = strings.TrimSpace(plan.DestinationRegion)
	plan.DestinationRepositoryPrefix = strings.Trim(strings.TrimSpace(plan.DestinationRepositoryPrefix), "/")
	if plan.DestinationRegistry == "" || plan.DestinationRegion == "" || plan.DestinationRepositoryPrefix == "" {
		return plan, "", "", errors.New("destination registry, region, and repository prefix are required")
	}
	kind, registryID := "", ""
	if match := privateECRRegistryPattern.FindStringSubmatch(plan.DestinationRegistry); match != nil {
		if match[2] != plan.DestinationRegion {
			return plan, "", "", errors.Errorf("destination registry %q is not in destination region %q", plan.DestinationRegistry, plan.DestinationRegion)
		}
		kind, registryID = destinationKindPrivateECR, match[1]
	} else if match := artifactRegistryPattern.FindStringSubmatch(plan.DestinationRegistry); match != nil {
		if match[1] != plan.DestinationRegion {
			return plan, "", "", errors.Errorf("destination registry %q is not in destination region %q", plan.DestinationRegistry, plan.DestinationRegion)
		}
		if plan.DestinationRepositoryPrefix != artifactRegistryRepositoryPrefix {
			return plan, "", "", errors.Errorf("Artifact Registry repository prefix must be %q, got %q", artifactRegistryRepositoryPrefix, plan.DestinationRepositoryPrefix)
		}
		kind = destinationKindArtifactRegistry
	} else {
		return plan, "", "", errors.Errorf("destination registry %q is not a private ECR or Artifact Registry registry", plan.DestinationRegistry)
	}
	if !repositoryNamePattern.MatchString(plan.DestinationRepositoryPrefix) {
		return plan, "", "", errors.Errorf("destination repository prefix %q is invalid", plan.DestinationRepositoryPrefix)
	}
	if len(plan.Artifacts) == 0 {
		return plan, "", "", errors.New("manual copy plan contains no artifacts")
	}
	artifacts := make([]model.ManagedArtifactManualCopyArtifact, 0, len(plan.Artifacts))
	for _, artifact := range plan.Artifacts {
		artifact.ArtifactKey = strings.TrimSpace(artifact.ArtifactKey)
		artifact.CopySourceRef = strings.TrimSpace(artifact.CopySourceRef)
		artifact.SourceDigest = strings.TrimSpace(artifact.SourceDigest)
		artifact.Version = strings.TrimSpace(artifact.Version)
		artifact.RelativePath = strings.Trim(strings.TrimSpace(artifact.RelativePath), "/")
		if artifact.ArtifactKey == "" || artifact.CopySourceRef == "" || artifact.SourceDigest == "" || artifact.Version == "" {
			return plan, "", "", errors.Errorf("artifact %q is missing key, source, digest, or version", artifact.ArtifactKey)
		}
		if strings.HasPrefix(artifact.CopySourceRef, "http://") || strings.HasPrefix(artifact.CopySourceRef, "https://") {
			return plan, "", "", errors.Errorf("artifact %q has a non-OCI source %q; manual copy supports OCI registry sources only", artifact.ArtifactKey, artifact.CopySourceRef)
		}
		if !sha256DigestPattern.MatchString(artifact.SourceDigest) {
			return plan, "", "", errors.Errorf("artifact %q has an invalid source digest %q", artifact.ArtifactKey, artifact.SourceDigest)
		}
		if !tagPattern.MatchString(artifact.Version) {
			return plan, "", "", errors.Errorf("artifact %q has an invalid version tag %q", artifact.ArtifactKey, artifact.Version)
		}
		if !repositoryNamePattern.MatchString(artifact.RelativePath) {
			return plan, "", "", errors.Errorf("artifact %q has an invalid relative path %q", artifact.ArtifactKey, artifact.RelativePath)
		}
		artifacts = append(artifacts, artifact)
	}
	plan.Artifacts = artifacts
	return plan, kind, registryID, nil
}

func (r *runner) run(ctx context.Context) error {
	staged := make([]*stagedArtifact, 0, len(r.plan.Artifacts))
	for _, artifact := range r.plan.Artifacts {
		item, err := r.stage(ctx, artifact)
		if err != nil {
			return errors.Wrapf(err, "stage managed artifact %s", artifact.ArtifactKey)
		}
		staged = append(staged, item)
	}
	for _, hook := range []struct{ name, executable string }{
		{name: "customer vetter", executable: r.options.Vetter},
		{name: "customer signer", executable: r.options.Signer},
	} {
		if strings.TrimSpace(hook.executable) == "" {
			continue
		}
		for _, item := range staged {
			if item.published {
				continue
			}
			var credentials *aws.Credentials
			if r.hookCredentials != nil {
				resolved, err := r.hookCredentials.Retrieve(ctx)
				if err != nil {
					return errors.Wrap(err, "retrieve AWS credentials for customer hooks")
				}
				credentials = &resolved
			}
			if err := executeHook(ctx, hook.executable, hook.name, r.hookInput(item), credentials); err != nil {
				return errors.Wrapf(err, "managed artifact %s", item.artifact.ArtifactKey)
			}
		}
	}
	for _, item := range staged {
		if err := r.publish(ctx, item); err != nil {
			return errors.Wrapf(err, "publish managed artifact %s", item.artifact.ArtifactKey)
		}
	}
	return nil
}

func (r *runner) stage(ctx context.Context, artifact model.ManagedArtifactManualCopyArtifact) (*stagedArtifact, error) {
	repositoryName := r.plan.DestinationRepositoryPrefix + "/" + artifact.RelativePath
	if r.kind != destinationKindArtifactRegistry {
		if err := r.ensureRepository(ctx, repositoryName); err != nil {
			return nil, err
		}
	}
	destination, err := r.openDestination(repositoryName)
	if err != nil {
		return nil, err
	}
	item := &stagedArtifact{artifact: artifact, repositoryName: repositoryName, destination: destination}
	if r.kind != destinationKindArtifactRegistry {
		item.stagingTag = stagingTag(artifact)
	}
	// Artifacts already published by a previous run are not copied or re-hooked.
	published, found, err := resolveTag(ctx, destination, artifact.Version)
	if err != nil {
		return nil, err
	}
	if found && published.Digest.String() == artifact.SourceDigest {
		item.descriptor = published
		item.published = true
		return item, nil
	}
	if item.stagingTag == "" {
		descriptor, err := r.stageByDigest(ctx, artifact, destination)
		if err != nil {
			return nil, err
		}
		if err = r.verifyStaged(ctx, artifact, destination, descriptor); err != nil {
			return nil, err
		}
		item.descriptor = descriptor
		return item, nil
	}
	descriptor, found, err := resolveTag(ctx, destination, item.stagingTag)
	if err != nil {
		return nil, err
	}
	if !found || descriptor.Digest.String() != artifact.SourceDigest {
		source, err := r.openSource(artifact.CopySourceRef)
		if err != nil {
			return nil, err
		}
		descriptor, err = oras.ExtendedCopy(ctx, source, artifact.SourceDigest, destination, item.stagingTag, oras.DefaultExtendedCopyOptions)
		if err != nil {
			return nil, errors.Wrap(err, "copy artifact to staging tag")
		}
		if descriptor.Digest.String() != artifact.SourceDigest {
			return nil, errors.Errorf("copied digest mismatch: expected %s, got %s", artifact.SourceDigest, descriptor.Digest)
		}
	}
	if err = r.verifyStaged(ctx, artifact, destination, descriptor); err != nil {
		return nil, err
	}
	item.descriptor = descriptor
	return item, nil
}

// stageByDigest copies an artifact and its referrers without tagging it. The
// copy skips content already in the destination but still copies referrers an
// interrupted earlier run left behind.
func (r *runner) stageByDigest(ctx context.Context, artifact model.ManagedArtifactManualCopyArtifact, destination oras.Target) (ocispec.Descriptor, error) {
	source, err := r.openSource(artifact.CopySourceRef)
	if err != nil {
		return ocispec.Descriptor{}, err
	}
	descriptor, err := source.Resolve(ctx, artifact.SourceDigest)
	if err != nil {
		return ocispec.Descriptor{}, errors.Wrap(err, "resolve source artifact")
	}
	if descriptor.Digest.String() != artifact.SourceDigest {
		return ocispec.Descriptor{}, errors.Errorf("source digest mismatch: expected %s, got %s", artifact.SourceDigest, descriptor.Digest)
	}
	if err = oras.ExtendedCopyGraph(ctx, source, destination, descriptor, oras.DefaultExtendedCopyGraphOptions); err != nil {
		return ocispec.Descriptor{}, errors.Wrap(err, "copy artifact by digest")
	}
	return descriptor, nil
}

func (r *runner) verifyStaged(ctx context.Context, artifact model.ManagedArtifactManualCopyArtifact, destination oras.ReadOnlyTarget, descriptor ocispec.Descriptor) error {
	if artifact.Type == helmChartArtifactType && strings.TrimSpace(artifact.SourceChecksum) != "" {
		return verifyHelmChartChecksum(ctx, destination, descriptor, artifact.SourceChecksum)
	}
	return nil
}

func (r *runner) ensureRepository(ctx context.Context, repositoryName string) error {
	_, err := r.ecr.DescribeRepositories(ctx, &ecr.DescribeRepositoriesInput{RegistryId: aws.String(r.registryID), RepositoryNames: []string{repositoryName}})
	if err == nil {
		return nil
	}
	var notFound *types.RepositoryNotFoundException
	if !errors.As(err, &notFound) {
		return errors.Wrapf(err, "describe destination repository %s", repositoryName)
	}
	_, err = r.ecr.CreateRepository(ctx, &ecr.CreateRepositoryInput{RegistryId: aws.String(r.registryID), RepositoryName: aws.String(repositoryName)})
	var exists *types.RepositoryAlreadyExistsException
	if err != nil && !errors.As(err, &exists) {
		return errors.Wrapf(err, "create destination repository %s", repositoryName)
	}
	return nil
}

func (r *runner) publish(ctx context.Context, item *stagedArtifact) error {
	for _, tag := range []string{immutableAliasTag(item.artifact.Version, item.artifact.SourceDigest), item.artifact.Version} {
		if tag == "" {
			continue
		}
		descriptor, found, err := resolveTag(ctx, item.destination, tag)
		if err != nil {
			return err
		}
		if found && descriptor.Digest == item.descriptor.Digest {
			continue
		}
		if err = item.destination.Tag(ctx, item.descriptor, tag); err != nil {
			return errors.Wrapf(err, "publish tag %s", tag)
		}
	}
	if item.stagingTag != "" {
		r.removeStagingTag(ctx, item)
	}
	return nil
}

// removeStagingTag untags the staging reference; the image stays reachable
// through its published tags.
func (r *runner) removeStagingTag(ctx context.Context, item *stagedArtifact) {
	output, err := r.ecr.BatchDeleteImage(ctx, &ecr.BatchDeleteImageInput{
		RegistryId:     aws.String(r.registryID),
		RepositoryName: aws.String(item.repositoryName),
		ImageIds:       []types.ImageIdentifier{{ImageTag: aws.String(item.stagingTag)}},
	})
	if err == nil && output != nil {
		for _, failure := range output.Failures {
			if failure.FailureCode != types.ImageFailureCodeImageNotFound && failure.FailureCode != types.ImageFailureCodeImageTagDoesNotMatchDigest {
				err = errors.Errorf("%s: %s", failure.FailureCode, aws.ToString(failure.FailureReason))
				break
			}
		}
	}
	if err != nil {
		_, _ = fmt.Fprintf(r.warnings, "warning: failed to remove staging tag %s from %s: %v\n", item.stagingTag, item.repositoryName, err)
	}
}

func (r *runner) hookInput(item *stagedArtifact) HookInput {
	destinationRef := r.plan.DestinationRegistry + "/" + item.repositoryName + "@" + item.descriptor.Digest.String()
	if item.stagingTag != "" {
		destinationRef = r.plan.DestinationRegistry + "/" + item.repositoryName + ":" + item.stagingTag
	}
	return HookInput{
		ArtifactKey:       item.artifact.ArtifactKey,
		SourceRef:         item.artifact.SourceRef,
		DestinationRef:    destinationRef,
		DestinationDigest: item.descriptor.Digest.String(),
		DestinationRegion: r.plan.DestinationRegion,
		DestinationKind:   r.destinationKind(),
		AWSProfile:        r.options.AWSProfile,
	}
}

// destinationKind is the runner's destination kind; a runner without one copies
// to private ECR.
func (r *runner) destinationKind() string {
	if r.kind == "" {
		return destinationKindPrivateECR
	}
	return r.kind
}

func resolveTag(ctx context.Context, target oras.ReadOnlyTarget, tag string) (ocispec.Descriptor, bool, error) {
	descriptor, err := target.Resolve(ctx, tag)
	if errors.Is(err, errdef.ErrNotFound) {
		return ocispec.Descriptor{}, false, nil
	}
	if err != nil {
		return ocispec.Descriptor{}, false, errors.Wrapf(err, "resolve destination tag %s", tag)
	}
	return descriptor, true, nil
}

func stagingTag(artifact model.ManagedArtifactManualCopyArtifact) string {
	hash := sha256.Sum256([]byte(artifact.ArtifactKey + "\x00" + artifact.SourceDigest))
	return "manual-" + hex.EncodeToString(hash[:12])
}

func verifyHelmChartChecksum(ctx context.Context, target oras.ReadOnlyTarget, manifestDescriptor ocispec.Descriptor, expectedChecksum string) error {
	expectedChecksum = strings.TrimSpace(expectedChecksum)
	if !sha256DigestPattern.MatchString(expectedChecksum) {
		return errors.Errorf("invalid SHA-256 Helm chart checksum %q", expectedChecksum)
	}
	manifestReader, err := target.Fetch(ctx, manifestDescriptor)
	if err != nil {
		return errors.Wrap(err, "fetch Helm chart OCI manifest")
	}
	defer manifestReader.Close()
	var manifest ocispec.Manifest
	if err = json.NewDecoder(io.LimitReader(manifestReader, maxManifestBytes)).Decode(&manifest); err != nil {
		return errors.Wrap(err, "decode Helm chart OCI manifest")
	}
	var chartLayer *ocispec.Descriptor
	for index := range manifest.Layers {
		if manifest.Layers[index].MediaType == helmChartContentMediaType {
			if chartLayer != nil {
				return errors.New("Helm chart OCI manifest contains multiple chart layers")
			}
			chartLayer = &manifest.Layers[index]
		}
	}
	if chartLayer == nil {
		return errors.New("Helm chart OCI manifest is missing its chart layer")
	}
	layerReader, err := target.Fetch(ctx, *chartLayer)
	if err != nil {
		return errors.Wrap(err, "fetch Helm chart OCI layer")
	}
	defer layerReader.Close()
	hasher := sha256.New()
	if _, err = io.Copy(hasher, layerReader); err != nil {
		return errors.Wrap(err, "calculate Helm chart checksum")
	}
	expected, _ := hex.DecodeString(strings.TrimPrefix(expectedChecksum, "sha256:"))
	if actual := hasher.Sum(nil); !bytes.Equal(actual, expected) {
		return errors.Errorf("Helm chart checksum mismatch: expected %s, got sha256:%x", expectedChecksum, actual)
	}
	return nil
}

// dockerAuthClient authenticates with the operator's Docker credential store,
// including credential helpers such as docker-credential-gcloud.
func dockerAuthClient() *auth.Client {
	client := &auth.Client{Client: retry.DefaultClient, Cache: auth.NewCache(), Credential: credentials.Credential(credentials.NewMemoryStore())}
	if store, err := credentials.NewStoreFromDocker(credentials.StoreOptions{}); err == nil {
		client.Credential = credentials.Credential(store)
	}
	return client
}

func destinationAuthClient(ctx context.Context, client *ecr.Client, registryHost string) (*auth.Client, error) {
	output, err := client.GetAuthorizationToken(ctx, &ecr.GetAuthorizationTokenInput{})
	if err != nil {
		return nil, errors.Wrap(err, "get destination ECR authorization token")
	}
	if len(output.AuthorizationData) == 0 || output.AuthorizationData[0].AuthorizationToken == nil {
		return nil, errors.New("destination ECR returned no authorization token")
	}
	decoded, err := base64.StdEncoding.DecodeString(aws.ToString(output.AuthorizationData[0].AuthorizationToken))
	if err != nil {
		return nil, errors.Wrap(err, "decode destination ECR authorization token")
	}
	username, password, found := strings.Cut(string(decoded), ":")
	if !found || username == "" || password == "" {
		return nil, errors.New("destination ECR returned an invalid authorization token")
	}
	return &auth.Client{
		Client:     retry.DefaultClient,
		Cache:      auth.NewCache(),
		Credential: auth.StaticCredential(registryHost, auth.Credential{Username: username, Password: password}),
	}, nil
}

// executeHook writes hook output to stderr so it never mixes with command output.
// Non-nil credentials replace any inherited AWS credential variables so hooks
// authenticate as the same identity as the copy.
func executeHook(ctx context.Context, executable, name string, input HookInput, credentials *aws.Credentials) error {
	payload, err := json.Marshal(input)
	if err != nil {
		return errors.Wrap(err, "encode customer hook input")
	}
	command := exec.CommandContext(ctx, executable) // #nosec G204 -- the executable is an explicit operator-provided hook; no shell is involved.
	command.Stdin = bytes.NewReader(payload)
	command.Stdout = os.Stderr
	command.Stderr = os.Stderr
	environment := os.Environ()
	if credentials != nil {
		environment = slices.DeleteFunc(environment, func(entry string) bool {
			key, _, _ := strings.Cut(entry, "=")
			return slices.Contains(hookCredentialEnvironmentKeys, strings.ToUpper(key))
		})
		environment = append(environment,
			"AWS_ACCESS_KEY_ID="+credentials.AccessKeyID,
			"AWS_SECRET_ACCESS_KEY="+credentials.SecretAccessKey)
		if credentials.SessionToken != "" {
			environment = append(environment, "AWS_SESSION_TOKEN="+credentials.SessionToken)
		}
		if credentials.CanExpire {
			environment = append(environment, "AWS_CREDENTIAL_EXPIRATION="+credentials.Expires.UTC().Format(time.RFC3339))
		}
	}
	// The destination region is an AWS region only for private ECR.
	if input.DestinationKind != destinationKindArtifactRegistry {
		environment = append(environment, "AWS_REGION="+input.DestinationRegion, "AWS_DEFAULT_REGION="+input.DestinationRegion)
	}
	if input.AWSProfile != "" {
		environment = append(environment, "AWS_PROFILE="+input.AWSProfile)
	}
	command.Env = environment
	if err = command.Run(); err != nil {
		return errors.Wrapf(err, "%s failed", name)
	}
	return nil
}

func immutableAliasTag(version, digest string) string {
	digestHex := strings.TrimPrefix(strings.TrimSpace(digest), "sha256:")
	version = strings.TrimSpace(version)
	if version == "" || digestHex == "" {
		return ""
	}
	if len(digestHex) > 16 {
		digestHex = digestHex[:16]
	}
	suffix := "-sha256-" + digestHex
	if len(version) > 128-len(suffix) {
		version = version[:128-len(suffix)]
	}
	return version + suffix
}
