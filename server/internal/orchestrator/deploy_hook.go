package orchestrator

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/ptkrisnaanggara/goploy/internal/store/db"
)

// A deploy hook lets a CI pipeline (GitLab CI, GitHub Actions, any job that can run curl) start a
// deployment of one service. Each service has at most one token; only its SHA-256 is stored.

const (
	deployHookKeyPrefix   = "deploy_hook:"
	deployHookTokenPrefix = "gpdh_"
	// DeployHookPath is the public route a pipeline calls, with the service id appended.
	DeployHookPath = "/api/v1/hooks/deploy/"
)

var (
	// ErrDeployHookDisabled means the service has no deploy hook token.
	ErrDeployHookDisabled = errors.New("deploy hook is not enabled for this service")
	// ErrDeployHookBadRequest wraps a request the hook refuses before deploying anything.
	ErrDeployHookBadRequest = errors.New("invalid deploy hook request")

	commitHashPattern = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
	imageRefPattern   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._\-/:@]*$`)
)

type deployHookRecord struct {
	Hash        string     `json:"hash"`
	TokenPrefix string     `json:"tokenPrefix"`
	CreatedAt   time.Time  `json:"createdAt"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty"`
}

// DeployHookInfo describes a service's deploy hook without its secret.
type DeployHookInfo struct {
	Enabled     bool   `json:"enabled"`
	Path        string `json:"path"`
	TokenPrefix string `json:"tokenPrefix,omitempty"`
	CreatedAt   string `json:"createdAt,omitempty"`
	LastUsedAt  string `json:"lastUsedAt,omitempty"`
}

// DeployHookRequest is what a pipeline may send. Every field is optional.
type DeployHookRequest struct {
	// Image replaces the tag or digest of an image service's image, e.g.
	// registry.gitlab.com/group/app:1a2b3c4d. The repository part must stay the same.
	Image string `json:"image"`
	// CommitHash pins the commit a git service builds.
	CommitHash string `json:"commitHash"`
	// Branch overrides the branch a git service builds.
	Branch string `json:"branch"`
	// Message is shown as the deployment's description, e.g. the commit title.
	Message string `json:"message"`
	// Source names the caller in the audit log, e.g. "gitlab-ci".
	Source string `json:"source"`
}

func deployHookKey(serviceID string) string { return deployHookKeyPrefix + serviceID }

func hashDeployHookToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (o *Orchestrator) loadDeployHook(ctx context.Context, serviceID string) (*deployHookRecord, error) {
	row, err := o.queries.GetSetting(ctx, deployHookKey(serviceID))
	if err != nil || strings.TrimSpace(row.Value) == "" {
		return nil, ErrDeployHookDisabled
	}
	var rec deployHookRecord
	if err := json.Unmarshal([]byte(row.Value), &rec); err != nil || rec.Hash == "" {
		return nil, ErrDeployHookDisabled
	}
	return &rec, nil
}

func (o *Orchestrator) saveDeployHook(ctx context.Context, serviceID string, rec deployHookRecord) error {
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = o.queries.SetSetting(ctx, db.SetSettingParams{Key: deployHookKey(serviceID), Value: string(b)})
	return err
}

func deployHookInfo(serviceID string, rec *deployHookRecord) DeployHookInfo {
	info := DeployHookInfo{Path: DeployHookPath + serviceID}
	if rec == nil {
		return info
	}
	info.Enabled = true
	info.TokenPrefix = rec.TokenPrefix
	info.CreatedAt = rec.CreatedAt.UTC().Format(time.RFC3339)
	if rec.LastUsedAt != nil {
		info.LastUsedAt = rec.LastUsedAt.UTC().Format(time.RFC3339)
	}
	return info
}

// DeployHook reports whether a service has a deploy hook and when it was last used.
func (o *Orchestrator) DeployHook(ctx context.Context, serviceID string) (DeployHookInfo, error) {
	if _, err := o.queries.GetServiceByID(ctx, serviceID); err != nil {
		return DeployHookInfo{}, fmt.Errorf("service not found: %w", err)
	}
	rec, err := o.loadDeployHook(ctx, serviceID)
	if err != nil {
		return deployHookInfo(serviceID, nil), nil
	}
	return deployHookInfo(serviceID, rec), nil
}

// RotateDeployHook issues a new token for a service and invalidates the previous one. The token is
// returned once; only its hash is kept.
func (o *Orchestrator) RotateDeployHook(ctx context.Context, serviceID string) (string, DeployHookInfo, error) {
	if _, err := o.queries.GetServiceByID(ctx, serviceID); err != nil {
		return "", DeployHookInfo{}, fmt.Errorf("service not found: %w", err)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", DeployHookInfo{}, err
	}
	token := deployHookTokenPrefix + hex.EncodeToString(raw)
	rec := deployHookRecord{
		Hash:        hashDeployHookToken(token),
		TokenPrefix: token[:len(deployHookTokenPrefix)+6],
		CreatedAt:   time.Now().UTC(),
	}
	if err := o.saveDeployHook(ctx, serviceID, rec); err != nil {
		return "", DeployHookInfo{}, err
	}
	return token, deployHookInfo(serviceID, &rec), nil
}

// DisableDeployHook removes a service's token; calls with the old token are refused from then on.
func (o *Orchestrator) DisableDeployHook(ctx context.Context, serviceID string) error {
	return o.queries.DeleteSetting(ctx, deployHookKey(serviceID))
}

// VerifyDeployHook reports whether token is the current deploy hook token of the service.
func (o *Orchestrator) VerifyDeployHook(ctx context.Context, serviceID, token string) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}
	rec, err := o.loadDeployHook(ctx, serviceID)
	if err != nil {
		return false
	}
	want, err1 := hex.DecodeString(rec.Hash)
	got, err2 := hex.DecodeString(hashDeployHookToken(token))
	if err1 != nil || err2 != nil {
		return false
	}
	return subtle.ConstantTimeCompare(want, got) == 1
}

// imageRepository strips the tag or digest from an image reference.
func imageRepository(ref string) string {
	ref = strings.TrimSpace(ref)
	if i := strings.Index(ref, "@"); i >= 0 {
		ref = ref[:i]
	}
	// A colon after the last slash is a tag; one before it belongs to a registry port.
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i]
	}
	return ref
}

// TriggerDeployFromHook starts a deployment for a pipeline that presented a valid token. It only
// changes what a pipeline needs to change: the image tag of an image service, or the commit and
// branch of a git service.
func (o *Orchestrator) TriggerDeployFromHook(ctx context.Context, serviceID string, req DeployHookRequest) (*db.Deployment, error) {
	srv, err := o.queries.GetServiceByID(ctx, serviceID)
	if err != nil {
		return nil, fmt.Errorf("service not found: %w", err)
	}
	if strings.EqualFold(srv.Type, "database") {
		return nil, fmt.Errorf("%w: databases are not deployed from a pipeline", ErrDeployHookBadRequest)
	}

	image := strings.TrimSpace(req.Image)
	commit := strings.TrimSpace(req.CommitHash)
	branch := strings.TrimSpace(req.Branch)

	if image != "" {
		if srv.Repository != "" || srv.Image == "" {
			return nil, fmt.Errorf("%w: this service builds from git; send commitHash instead of image", ErrDeployHookBadRequest)
		}
		if len(image) > 512 || !imageRefPattern.MatchString(image) {
			return nil, fmt.Errorf("%w: image %q is not a valid image reference", ErrDeployHookBadRequest, image)
		}
		if imageRepository(image) != imageRepository(srv.Image) {
			return nil, fmt.Errorf("%w: image must stay in %s; change the repository in the service settings", ErrDeployHookBadRequest, imageRepository(srv.Image))
		}
	}
	if commit != "" && !commitHashPattern.MatchString(commit) {
		return nil, fmt.Errorf("%w: commitHash must be 7 to 64 hex characters", ErrDeployHookBadRequest)
	}
	if branch != "" && (len(branch) > 255 || strings.ContainsAny(branch, " \t\n~^:?*[\\")) {
		return nil, fmt.Errorf("%w: branch %q is not a valid branch name", ErrDeployHookBadRequest, branch)
	}
	if srv.Repository == "" {
		// An image or Compose service has no git checkout to pin.
		commit, branch = "", ""
	}

	if image != "" && image != srv.Image {
		if _, err := o.db.ExecContext(ctx, "UPDATE services SET image = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?", image, srv.ID); err != nil {
			return nil, err
		}
	}

	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "pipeline"
	}
	if len(source) > 40 {
		source = source[:40]
	}
	message := strings.TrimSpace(req.Message)
	if i := strings.IndexByte(message, '\n'); i >= 0 {
		message = message[:i]
	}
	if len(message) > 200 {
		message = message[:200]
	}
	if message == "" {
		message = "Deploy hook (" + source + ")"
	}

	dep, err := o.triggerDeployAs(ctx, srv.ID, branch, commit, "hook", message, nil)
	if err != nil {
		return nil, err
	}

	if rec, err := o.loadDeployHook(ctx, srv.ID); err == nil {
		now := time.Now().UTC()
		rec.LastUsedAt = &now
		_ = o.saveDeployHook(ctx, srv.ID, *rec)
	}

	meta := map[string]interface{}{"deploymentId": dep.ID, "source": source}
	if image != "" {
		meta["image"] = image
	}
	if commit != "" {
		meta["commitHash"] = commit
	}
	_, _ = o.RecordAudit(ctx, AuditLogInput{
		ActorName:  "Deploy hook (" + source + ")",
		Action:     "deploy_hook",
		TargetType: "service",
		TargetID:   srv.ID,
		TargetName: srv.Name,
		Metadata:   meta,
	})
	return dep, nil
}
