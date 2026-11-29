package main

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

type cartStore struct {
	path  string
	mu    sync.Mutex
	items map[string][]cartItem
}

type cartResponse struct {
	Items     []cartItem `json:"items"`
	Count     int        `json:"count"`
	Subtotal  int        `json:"subtotal"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

func newCartStore(path string) (*cartStore, error) {
	store := &cartStore{path: path, items: make(map[string][]cartItem)}
	if err := loadJSONFile(path, &store.items); err != nil {
		return nil, err
	}
	if store.items == nil {
		store.items = make(map[string][]cartItem)
	}
	return store, nil
}

func copyCartItems(source []cartItem) []cartItem {
	result := make([]cartItem, len(source))
	for index, item := range source {
		result[index] = item
		result[index].Items = copyAmounts(item.Items)
	}
	return result
}

func makeCartResponse(items []cartItem) cartResponse {
	response := cartResponse{Items: copyCartItems(items), UpdatedAt: time.Now().UTC()}
	for _, item := range items {
		response.Count += item.Quantity
		response.Subtotal += item.Price * item.Quantity
	}
	return response
}

func (s *cartStore) get(userID string) cartResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	return makeCartResponse(s.items[userID])
}

func (s *cartStore) add(userID string, item cartItem) (cartResponse, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.items[userID]
	if item.Type == "set" {
		for index := range items {
			if items[index].Key == item.Key {
				if items[index].Quantity+item.Quantity > 20 {
					return cartResponse{}, "Можно добавить не больше 20 одинаковых наборов.", nil
				}
				items[index].Quantity += item.Quantity
				s.items[userID] = items
				return makeCartResponse(items), "", saveJSONFile(s.path, s.items)
			}
		}
	}
	items = append(items, item)
	s.items[userID] = items
	return makeCartResponse(items), "", saveJSONFile(s.path, s.items)
}

func (s *cartStore) setQuantity(userID, key string, quantity int) (cartResponse, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.items[userID]
	for index := range items {
		if items[index].Key != key {
			continue
		}
		if quantity == 0 {
			s.items[userID] = append(items[:index], items[index+1:]...)
		} else {
			items[index].Quantity = quantity
		}
		return makeCartResponse(s.items[userID]), true, saveJSONFile(s.path, s.items)
	}
	return cartResponse{}, false, nil
}

func (s *cartStore) remove(userID, key string) (cartResponse, bool, error) {
	return s.setQuantity(userID, key, 0)
}

func (s *cartStore) clear(userID string) (cartResponse, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := len(s.items[userID])
	s.items[userID] = []cartItem{}
	return makeCartResponse(s.items[userID]), count, saveJSONFile(s.path, s.items)
}

func cartHandler(store *cartStore, catalog *catalog, auth *authService, notifications *notificationStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodDelete {
			methodNotAllowed(w, "GET, DELETE")
			return
		}
		current, ok := auth.requireUser(w, r)
		if !ok {
			return
		}
		if r.Method == http.MethodGet {
			writeJSON(w, http.StatusOK, store.get(current.ID))
			return
		}
		response, count, err := store.clear(current.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Не удалось очистить корзину.")
			return
		}
		if count > 0 {
			notifications.add(current.ID, "cart.cleared", "Корзина очищена", "Все товары удалены из серверной корзины.")
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func cartItemsHandler(store *cartStore, catalog *catalog, auth *authService, notifications *notificationStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		current, ok := auth.requireUser(w, r)
		if !ok {
			return
		}
		var input cartItem
		if err := decodeJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, "Проверьте JSON с товаром.")
			return
		}
		item, message := catalog.normalizeItem(input)
		if message != "" {
			writeError(w, http.StatusBadRequest, message)
			return
		}
		response, message, err := store.add(current.ID, item)
		if message != "" {
			writeError(w, http.StatusBadRequest, message)
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Не удалось сохранить корзину.")
			return
		}
		notifications.add(current.ID, "cart.added", "Товар добавлен в корзину", item.Name+" теперь в вашей серверной корзине.")
		writeJSON(w, http.StatusCreated, response)
	}
}

func cartItemHandler(store *cartStore, auth *authService, notifications *notificationStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch && r.Method != http.MethodDelete {
			methodNotAllowed(w, "PATCH, DELETE")
			return
		}
		current, ok := auth.requireUser(w, r)
		if !ok {
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/api/cart/items/")
		if key == "" || strings.Contains(key, "/") {
			writeError(w, http.StatusNotFound, "Товар в корзине не найден.")
			return
		}
		quantity := 0
		if r.Method == http.MethodPatch {
			var input struct {
				Quantity int `json:"quantity"`
			}
			if err := decodeJSON(w, r, &input); err != nil {
				writeError(w, http.StatusBadRequest, "Проверьте JSON с количеством.")
				return
			}
			if input.Quantity < 0 || input.Quantity > 20 {
				writeError(w, http.StatusBadRequest, "Количество должно быть от 0 до 20. Ноль удаляет товар.")
				return
			}
			quantity = input.Quantity
		}
		response, found, err := store.setQuantity(current.ID, key, quantity)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Не удалось обновить корзину.")
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "Товар в корзине не найден.")
			return
		}
		if r.Method == http.MethodPatch && quantity > 0 {
			notifications.add(current.ID, "cart.updated", "Корзина обновлена", "Количество товара изменено.")
		} else {
			notifications.add(current.ID, "cart.removed", "Товар удалён", "Товар удалён из серверной корзины.")
		}
		writeJSON(w, http.StatusOK, response)
	}
}
