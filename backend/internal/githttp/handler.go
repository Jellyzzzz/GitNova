package githttp

import (
	"context"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/Jellyzzzz/GitNova/backend/internal/gittransport"
	"github.com/Jellyzzzz/GitNova/backend/internal/identity"
	"github.com/Jellyzzzz/GitNova/backend/internal/pat"
	"github.com/Jellyzzzz/GitNova/backend/internal/repository"
)

type UserLookup interface {
	FindUserByName(
		context.Context,
		string,
	) (*identity.User, error)
}
type RepositoryLookup interface {
	FindByOwnerAndName(
		context.Context,
		int64,
		string,
	) (*repository.Repository, error)
}
type PATAuthenticator interface {
	Authenticate(
		context.Context,
		string,
		string,
	) (*identity.User, *pat.Token, error)
}
type Backend interface {
	Serve(
		http.ResponseWriter,
		*http.Request,
		gittransport.Invocation,
	)
}
type Handler struct {
	users        UserLookup
	repositories RepositoryLookup
	pats         PATAuthenticator
	backend      Backend
}

func NewHandler(
	users UserLookup,
	repos RepositoryLookup,
	pats PATAuthenticator,
	backend Backend,
) *Handler {
	return &Handler{
		users:        users,
		repositories: repos,
		pats:         pats,
		backend:      backend,
	}
}

var gitURL = regexp.MustCompile(
	`^/git/([A-Za-z0-9][A-Za-z0-9_-]{2,63})/([A-Za-z0-9][A-Za-z0-9._-]{0,99})\.git/(info/refs|git-upload-pack|git-receive-pack)$`,
)

func classify(r *http.Request) (string, string, gittransport.Service, bool, bool) {
	parts := gitURL.FindStringSubmatch(r.URL.Path)
	if parts == nil {
		return "", "", "", false, false
	}
	// A repository name cannot itself end in .git or a dot.
	name := parts[2]
	if strings.HasSuffix(name, ".") ||
		strings.HasSuffix(strings.ToLower(name), ".git") {
		return "", "", "", false, false
	}
	var service gittransport.Service
	discovery := false

	switch parts[3] {
	case "info/refs":
		if r.Method != http.MethodGet {
			return "", "", "", false, false
		}
		discovery = true

		switch r.URL.Query().Get("service") {
		case "git-upload-pack":
			service = gittransport.UploadPack
		case "git-receive-pack":
			service = gittransport.ReceivePack
		default:
			return "", "", "", false, false
		}
	case "git-upload-pack":
		if r.Method != http.MethodPost {
			return "", "", "", false, false
		}
		service = gittransport.UploadPack
	case "git-receive-pack":
		if r.Method != http.MethodPost {
			return "", "", "", false, false
		}
		service = gittransport.ReceivePack

	default:
		return "", "", "", false, false
	}
	return parts[1], name, service, discovery, true
}
func challenge(w http.ResponseWriter) {
	w.Header().Set(
		"WWW-Authenticate",
		`Basic realm="GitNova Git", charset="UTF-8"`,
	)
	w.Header().Set("Cache-Control", "no-store")

	http.Error(
		w,
		"Git authentication required",
		http.StatusUnauthorized,
	)
}

func unavailable(w http.ResponseWriter, err error) {
	log.Printf("Git HTTP lookup failed: %v", err)

	http.Error(
		w,
		"Git service unavailable",
		http.StatusServiceUnavailable,
	)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ownerName, repoName, service, discovery, ok := classify(r)
	if !ok {
		http.NotFound(w, r)
		return
	}

	// Validate supplied credentials before repository lookup.
	// This reduces private repository existence disclosure.
	authorization := r.Header.Get("Authorization")

	var user *identity.User
	var credential *pat.Token

	if authorization != "" {
		username, secret, ok := r.BasicAuth()
		if !ok {
			challenge(w)
			return
		}
		var authErr error

		user, credential, authErr = h.pats.Authenticate(
			r.Context(),
			username,
			secret,
		)
		switch {
		case errors.Is(authErr, pat.ErrInvalidToken):
			challenge(w)
			return

		case authErr != nil:
			unavailable(w, authErr)
			return
		}
	}
	// Resolve the stable Repository UUID using MySQL.
	// The URL is never used directly as a disk path.
	owner, err := h.users.FindUserByName(
		r.Context(),
		ownerName,
	)

	switch {
	case errors.Is(err, identity.ErrUserNotFound):
		h.hideMissing(w, r)
		return

	case err != nil:
		unavailable(w, err)
		return
	}

	repo, err := h.repositories.FindByOwnerAndName(
		r.Context(),
		owner.ID,
		repoName,
	)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		h.hideMissing(w, r)
		return

	case err != nil:
		unavailable(w, err)
		return
	}

	wantsWrite := service == gittransport.ReceivePack

	// Public repositories allow anonymous upload-pack.
	if !wantsWrite &&
		repo.Visibility == repository.Public &&
		authorization == "" {
		h.backend.Serve(
			w,
			r,
			gittransport.Invocation{
				RepositoryID: repo.ID,
				Service:      service,
				Discovery:    discovery,
			},
		)
		return
	}

	// Private reads and all writes require a PAT.
	if user == nil {
		challenge(w)
		return
	}

	if !credential.Scope.Allows(wantsWrite) {
		if repo.Visibility == repository.Private {
			http.NotFound(w, r)
		} else {
			http.Error(
				w,
				"PAT does not permit this operation",
				http.StatusForbidden,
			)
		}
		return
	}

	// Owner-only authorization for this stage.
	// Accepted collaborators will be added later.
	if user.ID != repo.OwnerID {
		http.NotFound(w, r)
		return
	}

	h.backend.Serve(
		w,
		r,
		gittransport.Invocation{
			RepositoryID: repo.ID,
			Service:      service,
			Discovery:    discovery,
			UserID:       user.ID,
		},
	)
}
func (h *Handler) hideMissing(
	w http.ResponseWriter,
	r *http.Request,
) {
	if r.Header.Get("Authorization") == "" {
		challenge(w)
		return
	}

	http.NotFound(w, r)
}
