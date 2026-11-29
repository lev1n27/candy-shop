package main

import (
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

type notification struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	Type      string    `json:"type"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"createdAt"`
}

type notificationStore struct {
	path  string
	mu    sync.Mutex
	items []notification
}

func newNotificationStore(path string) (*notificationStore, error) {
	store := &notificationStore{path: path}
	if err := loadJSONFile(path, &store.items); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *notificationStore) add(userID, kind, title, message string) {
	if userID == "" {
		return
	}
	id, err := randomID(16)
	if err != nil {
		log.Printf("create notification id: %v", err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = append(s.items, notification{
		ID:        id,
		UserID:    userID,
		Type:      kind,
		Title:     title,
		Message:   message,
		CreatedAt: time.Now().UTC(),
	})
	if len(s.items) > 10000 {
		s.items = s.items[len(s.items)-10000:]
	}
	if err := saveJSONFile(s.path, s.items); err != nil {
		log.Printf("save notifications: %v", err)
	}
}

func (s *notificationStore) listHandler(auth *authService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		current, ok := auth.requireUser(w, r)
		if !ok {
			return
		}
		s.mu.Lock()
		items := make([]notification, 0)
		unread := 0
		for index := len(s.items) - 1; index >= 0; index-- {
			if s.items[index].UserID != current.ID {
				continue
			}
			items = append(items, s.items[index])
			if !s.items[index].Read {
				unread++
			}
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "unread": unread})
	}
}

func (s *notificationStore) readAllHandler(auth *authService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		current, ok := auth.requireUser(w, r)
		if !ok {
			return
		}
		s.mu.Lock()
		for index := range s.items {
			if s.items[index].UserID == current.ID {
				s.items[index].Read = true
			}
		}
		if err := saveJSONFile(s.path, s.items); err != nil {
			s.mu.Unlock()
			writeError(w, http.StatusInternalServerError, "Не удалось обновить уведомления.")
			return
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]bool{"readAll": true})
	}
}

func (s *notificationStore) readHandler(auth *authService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/read") {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		current, ok := auth.requireUser(w, r)
		if !ok {
			return
		}
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/notifications/"), "/read")
		s.mu.Lock()
		defer s.mu.Unlock()
		for index := range s.items {
			if s.items[index].ID == id && s.items[index].UserID == current.ID {
				s.items[index].Read = true
				if err := saveJSONFile(s.path, s.items); err != nil {
					writeError(w, http.StatusInternalServerError, "Не удалось обновить уведомление.")
					return
				}
				writeJSON(w, http.StatusOK, map[string]bool{"read": true})
				return
			}
		}
		writeError(w, http.StatusNotFound, "Уведомление не найдено.")
	}
}
