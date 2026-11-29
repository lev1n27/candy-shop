package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	passwordIterations = 120000
	sessionDuration    = 7 * 24 * time.Hour
	sessionCookie      = "candy_session"
)

type user struct {
	ID           string    `json:"id"`
	Login        string    `json:"login"`
	Name         string    `json:"name"`
	PasswordHash string    `json:"-"`
	PasswordSalt string    `json:"-"`
	CreatedAt    time.Time `json:"createdAt"`
}

type storedUser struct {
	ID           string    `json:"id"`
	Login        string    `json:"login"`
	Name         string    `json:"name"`
	PasswordHash string    `json:"passwordHash"`
	PasswordSalt string    `json:"passwordSalt"`
	CreatedAt    time.Time `json:"createdAt"`
}

type session struct {
	UserID    string
	ExpiresAt time.Time
}

type authService struct {
	path          string
	notifications *notificationStore
	mu            sync.Mutex
	users         []storedUser
	sessions      map[string]session
}

type credentials struct {
	Login    string `json:"login"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

func newAuthService(path string, notifications *notificationStore) (*authService, error) {
	service := &authService{
		path:          path,
		notifications: notifications,
		sessions:      make(map[string]session),
	}
	if err := loadJSONFile(path, &service.users); err != nil {
		return nil, err
	}
	return service, nil
}

func derivePassword(password string, salt []byte) []byte {
	const blocks = 1
	result := make([]byte, 0, sha256.Size*blocks)
	for block := 1; block <= blocks; block++ {
		mac := hmac.New(sha256.New, []byte(password))
		mac.Write(salt)
		var counter [4]byte
		binary.BigEndian.PutUint32(counter[:], uint32(block))
		mac.Write(counter[:])
		value := mac.Sum(nil)
		digest := append([]byte(nil), value...)
		for iteration := 1; iteration < passwordIterations; iteration++ {
			mac = hmac.New(sha256.New, []byte(password))
			mac.Write(value)
			value = mac.Sum(nil)
			for index := range digest {
				digest[index] ^= value[index]
			}
		}
		result = append(result, digest...)
	}
	return result
}

func hashPassword(password string) (string, string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", "", err
	}
	hash := derivePassword(password, salt)
	return base64.RawStdEncoding.EncodeToString(hash), base64.RawStdEncoding.EncodeToString(salt), nil
}

func passwordMatches(password string, stored storedUser) bool {
	salt, err := base64.RawStdEncoding.DecodeString(stored.PasswordSalt)
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(stored.PasswordHash)
	if err != nil {
		return false
	}
	actual := derivePassword(password, salt)
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func publicUser(stored storedUser) user {
	return user{
		ID:        stored.ID,
		Login:     stored.Login,
		Name:      stored.Name,
		CreatedAt: stored.CreatedAt,
	}
}

func validateCredentials(input credentials) (string, string, string) {
	login := strings.ToLower(strings.TrimSpace(input.Login))
	name := strings.TrimSpace(input.Name)
	if length := utf8.RuneCountInString(login); length < 3 || length > 32 || strings.IndexFunc(login, unicode.IsSpace) >= 0 {
		return "", "", "Логин должен содержать от 3 до 32 символов без пробелов."
	}
	if length := utf8.RuneCountInString(input.Password); length < 8 || length > 72 {
		return "", "", "Пароль должен содержать от 8 до 72 символов."
	}
	if name == "" {
		name = login
	}
	if utf8.RuneCountInString(name) > 100 {
		return "", "", "Имя не должно превышать 100 символов."
	}
	return login, name, ""
}

func (a *authService) createSession(userID string) (string, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	a.mu.Lock()
	a.sessions[token] = session{UserID: userID, ExpiresAt: time.Now().Add(sessionDuration)}
	a.mu.Unlock()
	return token, nil
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionDuration.Seconds()),
		Expires:  time.Now().Add(sessionDuration),
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *authService) registerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var input credentials
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "Проверьте JSON с данными аккаунта.")
		return
	}
	login, name, message := validateCredentials(input)
	if message != "" {
		writeError(w, http.StatusBadRequest, message)
		return
	}
	hash, salt, err := hashPassword(input.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Не удалось создать аккаунт.")
		return
	}
	id, err := randomID(16)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Не удалось создать аккаунт.")
		return
	}

	a.mu.Lock()
	for _, existing := range a.users {
		if existing.Login == login {
			a.mu.Unlock()
			writeError(w, http.StatusConflict, "Такой логин уже занят.")
			return
		}
	}
	created := storedUser{
		ID:           id,
		Login:        login,
		Name:         name,
		PasswordHash: hash,
		PasswordSalt: salt,
		CreatedAt:    time.Now().UTC(),
	}
	a.users = append(a.users, created)
	if err := saveJSONFile(a.path, a.users); err != nil {
		a.users = a.users[:len(a.users)-1]
		a.mu.Unlock()
		writeError(w, http.StatusInternalServerError, "Не удалось сохранить аккаунт.")
		return
	}
	a.mu.Unlock()

	token, err := a.createSession(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Аккаунт создан, но не удалось открыть сессию.")
		return
	}
	setSessionCookie(w, r, token)
	a.notifications.add(id, "auth.welcome", "Добро пожаловать!", "Аккаунт создан. Теперь корзина и заказы привязаны к вашему профилю.")
	a.notifications.add(id, "promo.welcome", "Промокод на скидку", "Используйте промокод СЛАДКО, чтобы получить скидку 10%.")
	a.notifications.add(id, "system.info", "Безопасность аккаунта", "Не сообщайте пароль другим людям. Мы никогда не запрашиваем его в чате.")
	writeJSON(w, http.StatusCreated, map[string]any{"user": publicUser(created)})
}

func (a *authService) loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var input credentials
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "Проверьте JSON с логином и паролем.")
		return
	}
	login := strings.ToLower(strings.TrimSpace(input.Login))
	a.mu.Lock()
	var found storedUser
	exists := false
	for _, candidate := range a.users {
		if candidate.Login == login {
			found = candidate
			exists = true
			break
		}
	}
	a.mu.Unlock()
	if !exists || !passwordMatches(input.Password, found) {
		writeError(w, http.StatusUnauthorized, "Неверный логин или пароль.")
		return
	}
	token, err := a.createSession(found.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Не удалось открыть сессию.")
		return
	}
	setSessionCookie(w, r, token)
	a.notifications.add(found.ID, "security.login", "Выполнен вход", "В аккаунт был выполнен вход. Если это были не вы, смените пароль.")
	writeJSON(w, http.StatusOK, map[string]any{"user": publicUser(found)})
}

func (a *authService) logoutHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		a.mu.Lock()
		delete(a.sessions, cookie.Value)
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"loggedOut": true})
}

func (a *authService) currentUser(r *http.Request) (user, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return user{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	currentSession, ok := a.sessions[cookie.Value]
	if !ok || time.Now().After(currentSession.ExpiresAt) {
		delete(a.sessions, cookie.Value)
		return user{}, false
	}
	for _, stored := range a.users {
		if stored.ID == currentSession.UserID {
			return publicUser(stored), true
		}
	}
	return user{}, false
}

func (a *authService) requireUser(w http.ResponseWriter, r *http.Request) (user, bool) {
	current, ok := a.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "Войдите или зарегистрируйтесь.")
	}
	return current, ok
}

func (a *authService) meHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	current, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": current})
}
