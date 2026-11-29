package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

type orderRequest struct {
	Customer      customer     `json:"customer"`
	Delivery      delivery     `json:"delivery"`
	Items         []cartItem   `json:"items"`
	PromoCode     string       `json:"promoCode"`
	PaymentMethod string       `json:"paymentMethod"`
	PaymentCard   *paymentCard `json:"paymentCard,omitempty"`
	Total         int          `json:"total,omitempty"`
}

type customer struct {
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	Agreement bool   `json:"agreement"`
}

type delivery struct {
	Method  string `json:"method"`
	Address string `json:"address"`
	Comment string `json:"comment"`
}

type paymentCard struct {
	Brand  string `json:"brand"`
	Last4  string `json:"last4"`
	Expiry string `json:"expiry"`
	Holder string `json:"holder"`
}

type paymentMethod struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Demo        bool   `json:"demo"`
}

type paymentDetails struct {
	Method string `json:"method"`
	Status string `json:"status"`
}

type storedOrder struct {
	Number    string         `json:"number"`
	CreatedAt time.Time      `json:"createdAt"`
	UserID    string         `json:"userId,omitempty"`
	Status    string         `json:"status"`
	Order     orderRequest   `json:"order"`
	Totals    orderTotals    `json:"totals"`
	Payment   paymentDetails `json:"payment"`
}

type orderStore struct {
	path   string
	mu     sync.Mutex
	lastID int64
	orders []storedOrder
}

func paymentMethods() []paymentMethod {
	return []paymentMethod{
		{ID: "card_online", Name: "Банковская карта онлайн", Description: "Форма оплаты с сохранением только маски карты. Деньги не списываются.", Demo: true},
		{ID: "card_on_delivery", Name: "Картой при получении", Description: "Оплата курьеру или в точке самовывоза.", Demo: false},
		{ID: "cash", Name: "Наличными при получении", Description: "Оплата при получении заказа.", Demo: false},
	}
}

func paymentDetailsFor(method string) (paymentDetails, bool) {
	switch method {
	case "card_online", "card_online_demo":
		return paymentDetails{Method: "card_online", Status: "simulated_paid"}, true
	case "card_on_delivery", "cash":
		return paymentDetails{Method: method, Status: "pay_on_delivery"}, true
	default:
		return paymentDetails{}, false
	}
}

func paymentMethodsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": paymentMethods(), "realPaymentsEnabled": false})
}

func newOrderStore(path string) (*orderStore, error) {
	store := &orderStore{path: path, orders: make([]storedOrder, 0)}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	for scanner.Scan() {
		var order storedOrder
		if err := json.Unmarshal(scanner.Bytes(), &order); err != nil {
			return nil, err
		}
		store.orders = append(store.orders, order)
	}
	return store, scanner.Err()
}

func (s *orderStore) save(request orderRequest, userID string, totals orderTotals, payment paymentDetails) (storedOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := time.Now().UnixMilli()
	if id <= s.lastID {
		id = s.lastID + 1
	}
	s.lastID = id
	order := storedOrder{
		Number:    "СМ-" + time.UnixMilli(id).Format("20060102-150405.000"),
		CreatedAt: time.Now().UTC(),
		UserID:    userID,
		Status:    "new",
		Order:     request,
		Totals:    totals,
		Payment:   payment,
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return storedOrder{}, err
	}
	file, err := os.OpenFile(s.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return storedOrder{}, err
	}
	if err := json.NewEncoder(file).Encode(order); err != nil {
		file.Close()
		return storedOrder{}, err
	}
	if err := file.Close(); err != nil {
		return storedOrder{}, err
	}
	s.orders = append(s.orders, order)
	return order, nil
}

func (s *orderStore) list(userID string) []storedOrder {
	s.mu.Lock()
	defer s.mu.Unlock()
	orders := make([]storedOrder, 0)
	for index := len(s.orders) - 1; index >= 0; index-- {
		if s.orders[index].UserID == userID {
			orders = append(orders, s.orders[index])
		}
	}
	return orders
}

func prepareOrder(order *orderRequest, catalog *catalog) (orderTotals, paymentDetails, string) {
	order.Customer.Name = strings.TrimSpace(order.Customer.Name)
	order.Customer.Phone = strings.TrimSpace(order.Customer.Phone)
	order.Delivery.Address = strings.TrimSpace(order.Delivery.Address)
	order.Delivery.Comment = strings.TrimSpace(order.Delivery.Comment)
	order.PromoCode = strings.TrimSpace(order.PromoCode)
	if length := utf8.RuneCountInString(order.Customer.Name); length < 2 || length > 100 {
		return orderTotals{}, paymentDetails{}, "Введите имя длиной от 2 до 100 символов."
	}
	digits := 0
	for _, char := range order.Customer.Phone {
		if unicode.IsDigit(char) {
			digits++
		}
	}
	if digits != 11 {
		return orderTotals{}, paymentDetails{}, "Введите полный номер телефона."
	}
	if !order.Customer.Agreement {
		return orderTotals{}, paymentDetails{}, "Подтвердите согласие на обработку данных."
	}
	if order.Delivery.Method != "courier" && order.Delivery.Method != "pickup" {
		return orderTotals{}, paymentDetails{}, "Выберите способ получения заказа."
	}
	if order.Delivery.Method == "courier" {
		if length := utf8.RuneCountInString(order.Delivery.Address); length < 5 || length > 200 {
			return orderTotals{}, paymentDetails{}, "Введите адрес доставки длиной от 5 до 200 символов."
		}
	}
	if utf8.RuneCountInString(order.Delivery.Comment) > 500 {
		return orderTotals{}, paymentDetails{}, "Комментарий не должен превышать 500 символов."
	}
	if len(order.Items) == 0 || len(order.Items) > 100 {
		return orderTotals{}, paymentDetails{}, "Добавьте в заказ от 1 до 100 товаров."
	}
	for index := range order.Items {
		normalized, message := catalog.normalizeItem(order.Items[index])
		if message != "" {
			return orderTotals{}, paymentDetails{}, message
		}
		order.Items[index] = normalized
	}
	if order.PaymentMethod == "" {
		order.PaymentMethod = "card_on_delivery"
	}
	payment, ok := paymentDetailsFor(order.PaymentMethod)
	if !ok {
		return orderTotals{}, paymentDetails{}, "Выбран недоступный способ оплаты."
	}
	if payment.Method == "card_online" {
		card := order.PaymentCard
		if card == nil {
			return orderTotals{}, paymentDetails{}, "Заполните данные карты."
		}
		card.Holder = strings.TrimSpace(card.Holder)
		if length := utf8.RuneCountInString(card.Holder); length < 3 || length > 100 {
			return orderTotals{}, paymentDetails{}, "Введите имя владельца карты."
		}
		if len(card.Last4) != 4 || strings.IndexFunc(card.Last4, func(char rune) bool { return !unicode.IsDigit(char) }) >= 0 {
			return orderTotals{}, paymentDetails{}, "Некорректная маска номера карты."
		}
		expires, err := time.Parse("01/06", card.Expiry)
		if err != nil || !time.Now().Before(expires.AddDate(0, 1, 0)) {
			return orderTotals{}, paymentDetails{}, "Проверьте срок действия карты."
		}
		switch card.Brand {
		case "visa", "mastercard", "mir", "card":
		default:
			return orderTotals{}, paymentDetails{}, "Не удалось определить тип карты."
		}
	} else {
		order.PaymentCard = nil
	}
	totals, message := catalog.totals(order.Items, order.PromoCode, order.Delivery.Method)
	return totals, payment, message
}

func ordersHandler(store *orderStore, catalog *catalog, auth *authService, notifications *notificationStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			current, ok := auth.requireUser(w, r)
			if !ok {
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": store.list(current.ID)})
		case http.MethodPost:
			var order orderRequest
			if err := decodeJSON(w, r, &order); err != nil {
				writeError(w, http.StatusBadRequest, "Не удалось прочитать данные заказа.")
				return
			}
			totals, payment, message := prepareOrder(&order, catalog)
			if message != "" {
				writeError(w, http.StatusBadRequest, message)
				return
			}
			order.Total = totals.Total
			current, _ := auth.currentUser(r)
			saved, err := store.save(order, current.ID, totals, payment)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "Не удалось сохранить заказ. Попробуйте ещё раз.")
				return
			}
			notifications.add(current.ID, "order.created", "Заказ оформлен", "Заказ "+saved.Number+" принят. Сумма: "+stringInt(totals.Total)+" ₽.")
			paymentMessage := "Оплата при получении заказа " + saved.Number + "."
			if payment.Method == "card_online" {
				paymentMessage = "Форма онлайн-оплаты заказа " + saved.Number + " заполнена. Деньги не списываются."
			}
			notifications.add(current.ID, "payment.selected", "Способ оплаты выбран", paymentMessage)
			if order.PromoCode != "" {
				notifications.add(current.ID, "promo.applied", "Скидка применена", "К заказу применён промокод СЛАДКО.")
			}
			if order.Delivery.Method == "courier" {
				notifications.add(current.ID, "delivery.courier", "Курьерская доставка", "Заказ будет подготовлен к курьерской доставке.")
			} else {
				notifications.add(current.ID, "delivery.pickup", "Самовывоз", "Заказ можно будет забрать на Никольской, 10.")
			}
			response := map[string]any{
				"orderNumber":   saved.Number,
				"total":         totals.Total,
				"paymentMethod": payment.Method,
				"paymentStatus": payment.Status,
			}
			if order.PaymentCard != nil {
				response["cardMask"] = "**** **** **** " + order.PaymentCard.Last4
			}
			writeJSON(w, http.StatusCreated, response)
		default:
			methodNotAllowed(w, "GET, POST")
		}
	}
}
