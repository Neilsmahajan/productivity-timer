package auth

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"github.com/gorilla/sessions"
	"github.com/joho/godotenv"
	"github.com/markbates/goth"
	"github.com/markbates/goth/gothic"
	"github.com/markbates/goth/providers/google"
)

const (
	maxAge = 86400 * 30
)

type Service interface {
	GetUserFromSession(r *http.Request) (*goth.User, error)
	StoreUserInSession(w http.ResponseWriter, r *http.Request, user *goth.User) error
	ClearUserSession(w http.ResponseWriter, r *http.Request) error
}

type service struct{}

func NewAuth() Service {
	// Load .env file if it exists (for local development)
	// In production (Railway, etc.), env vars are set directly in the platform
	_ = godotenv.Load()

	googleClientId := os.Getenv("GOOGLE_KEY")
	googleClientSecret := os.Getenv("GOOGLE_SECRET")
	sessionSecret := os.Getenv("SESSION_SECRET")
	baseURL := os.Getenv("BASE_URL") // e.g., "https://your-app.railway.app" or "http://localhost:8080"
	appEnv := os.Getenv("APP_ENV")
	isProd := appEnv == "production"

	store := sessions.NewCookieStore([]byte(sessionSecret))
	store.MaxAge(maxAge)
	store.Options.Path = "/"
	store.Options.HttpOnly = true
	store.Options.Secure = isProd
	store.Options.SameSite = http.SameSiteLaxMode

	gothic.Store = store

	callbackURL := fmt.Sprintf("%s/auth/google/callback", baseURL)
	goth.UseProviders(google.New(googleClientId, googleClientSecret, callbackURL))

	return &service{}
}

// sessionUser is the part of goth.User kept in the session cookie.
type sessionUser struct {
	Provider  string
	Email     string
	Name      string
	FirstName string
	LastName  string
	NickName  string
	UserID    string
	AvatarURL string
}

func (s *service) StoreUserInSession(w http.ResponseWriter, r *http.Request, user *goth.User) error {
	session, err := gothic.Store.Get(r, "user-session")
	if err != nil {
		return err
	}

	// Store only the profile fields the app reads. The provider's access,
	// refresh and ID tokens stay out of the cookie: the cookie store signs
	// its contents but does not encrypt them, and nothing here calls Google
	// again after sign-in. The keys match goth.User, so GetUserFromSession
	// reads both these and older sessions.
	userJSON, err := json.Marshal(sessionUser{
		Provider:  user.Provider,
		Email:     user.Email,
		Name:      user.Name,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		NickName:  user.NickName,
		UserID:    user.UserID,
		AvatarURL: user.AvatarURL,
	})
	if err != nil {
		return err
	}

	session.Values["user"] = string(userJSON)
	return session.Save(r, w)
}

func (s *service) ClearUserSession(w http.ResponseWriter, r *http.Request) error {
	session, err := gothic.Store.Get(r, "user-session")
	if err != nil {
		return err
	}

	// Clear the session by setting MaxAge to -1
	session.Options.MaxAge = -1
	delete(session.Values, "user")

	return session.Save(r, w)
}

func (s *service) GetUserFromSession(r *http.Request) (*goth.User, error) {
	// Get the session
	session, err := gothic.Store.Get(r, "user-session")
	if err != nil {
		return nil, err
	}

	userValue := session.Values["user"]
	if userValue == nil {
		return nil, fmt.Errorf("no user in session")
	}

	// Unmarshal the user data
	userString, ok := userValue.(string)
	if !ok {
		return nil, fmt.Errorf("invalid session data")
	}

	var user goth.User
	if err = json.Unmarshal([]byte(userString), &user); err != nil {
		return nil, err
	}

	return &user, nil
}
