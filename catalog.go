package main

import (
	"encoding/json"
	"math"
	"os"
	"strings"
)

type catalog struct {
	Candies   []candy      `json:"candies"`
	Sets      []productSet `json:"sets"`
	Sizes     []setSize    `json:"sizes"`
	candyByID map[string]candy
	setByID   map[string]productSet
}

type candy struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Price       float64 `json:"price"`
	Weight      float64 `json:"weight"`
	IsAvailable bool    `json:"isAvailable"`
}

type productSet struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Price int    `json:"price"`
}

type setSize struct {
	Weight     int     `json:"weight"`
	Multiplier float64 `json:"multiplier"`
}

type cartItem struct {
	Key      string         `json:"key"`
	Type     string         `json:"type"`
	SetID    string         `json:"setId,omitempty"`
	Name     string         `json:"name,omitempty"`
	Mode     string         `json:"mode,omitempty"`
	Package  string         `json:"package,omitempty"`
	Weight   int            `json:"weight,omitempty"`
	Capacity int            `json:"capacity,omitempty"`
	Price    int            `json:"price"`
	Quantity int            `json:"quantity"`
	Items    map[string]int `json:"items,omitempty"`
}

type orderTotals struct {
	Subtotal int `json:"subtotal"`
	Discount int `json:"discount"`
	Delivery int `json:"delivery"`
	Total    int `json:"total"`
}

func loadCatalog(path string) (*catalog, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(string(data))
	raw = strings.TrimPrefix(raw, "window.CANDY_DATA =")
	raw = strings.TrimSpace(strings.TrimSuffix(raw, ";"))
	var loaded catalog
	if err := json.Unmarshal([]byte(raw), &loaded); err != nil {
		return nil, err
	}
	loaded.candyByID = make(map[string]candy, len(loaded.Candies))
	for _, item := range loaded.Candies {
		loaded.candyByID[item.ID] = item
	}
	loaded.setByID = make(map[string]productSet, len(loaded.Sets))
	for _, set := range loaded.Sets {
		loaded.setByID[set.ID] = set
	}
	return &loaded, nil
}

func (c *catalog) size(weight int) (setSize, bool) {
	for _, size := range c.Sizes {
		if size.Weight == weight {
			return size, true
		}
	}
	return setSize{}, false
}

func (c *catalog) normalizeItem(input cartItem) (cartItem, string) {
	if input.Quantity < 1 || input.Quantity > 20 {
		return cartItem{}, "Количество каждого товара должно быть от 1 до 20."
	}
	switch input.Type {
	case "set":
		set, ok := c.setByID[input.SetID]
		if !ok {
			return cartItem{}, "Готовый набор не найден."
		}
		size, ok := c.size(input.Weight)
		if !ok {
			return cartItem{}, "Выбран недоступный размер набора."
		}
		return cartItem{
			Key:      "set:" + set.ID + ":" + stringInt(size.Weight),
			Type:     "set",
			SetID:    set.ID,
			Name:     set.Name,
			Weight:   size.Weight,
			Price:    int(math.Round(float64(set.Price)*size.Multiplier/10) * 10),
			Quantity: input.Quantity,
		}, ""
	case "mix":
		return c.normalizeMix(input)
	default:
		return cartItem{}, "Неизвестный тип товара."
	}
}

func (c *catalog) normalizeMix(input cartItem) (cartItem, string) {
	if input.Package == "" {
		input.Package = "craft"
	}
	if input.Package != "craft" && input.Package != "gift" {
		return cartItem{}, "Выберите доступный тип упаковки."
	}
	if len(input.Items) == 0 || len(input.Items) > len(c.Candies) {
		return cartItem{}, "Микс должен содержать выбранные конфеты."
	}
	amount := 0
	price := 0.0
	weight := 0.0
	if input.Package == "gift" {
		price = 199
	}
	for id, quantity := range input.Items {
		item, ok := c.candyByID[id]
		if !ok || !item.IsAvailable || quantity <= 0 {
			return cartItem{}, "В миксе есть недоступная конфета или некорректное количество."
		}
		amount += quantity
		if input.Mode == "percent" {
			grams := float64(input.Weight) * float64(quantity) / 100
			weight += grams
			price += grams * item.Price / item.Weight
		} else {
			weight += item.Weight * float64(quantity)
			price += float64(quantity) * item.Price
		}
	}

	switch input.Mode {
	case "percent":
		if _, ok := c.size(input.Weight); !ok || amount != 100 {
			return cartItem{}, "Процентный микс должен иметь доступный вес и в сумме давать 100%."
		}
	case "pieces":
		if input.Capacity != 12 && input.Capacity != 24 && input.Capacity != 36 || amount != input.Capacity {
			return cartItem{}, "Поштучный микс должен быть полностью заполнен."
		}
		input.Weight = int(math.Round(weight))
	default:
		return cartItem{}, "Выберите режим микса: percent или pieces."
	}

	key := input.Key
	if key == "" {
		generated, err := randomID(8)
		if err != nil {
			return cartItem{}, "Не удалось создать микс."
		}
		key = "mix:" + generated
	}
	return cartItem{
		Key:      key,
		Type:     "mix",
		Name:     "Мой сладкий микс",
		Mode:     input.Mode,
		Package:  input.Package,
		Weight:   input.Weight,
		Capacity: input.Capacity,
		Price:    int(math.Round(price)),
		Quantity: input.Quantity,
		Items:    copyAmounts(input.Items),
	}, ""
}

func (c *catalog) totals(items []cartItem, promoCode, deliveryMethod string) (orderTotals, string) {
	subtotal := 0
	for _, item := range items {
		subtotal += item.Price * item.Quantity
	}
	discount := 0
	if promoCode != "" {
		if !strings.EqualFold(strings.TrimSpace(promoCode), "СЛАДКО") {
			return orderTotals{}, "Такой промокод не найден."
		}
		discount = int(math.Round(float64(subtotal) * 0.1))
	}
	deliveryPrice := 0
	if deliveryMethod == "courier" && subtotal-discount < 2500 {
		deliveryPrice = 350
	}
	result := orderTotals{
		Subtotal: subtotal,
		Discount: discount,
		Delivery: deliveryPrice,
		Total:    subtotal - discount + deliveryPrice,
	}
	if result.Total <= 0 || result.Total > 10_000_000 {
		return orderTotals{}, "Некорректная сумма заказа."
	}
	return result, ""
}

func copyAmounts(source map[string]int) map[string]int {
	result := make(map[string]int, len(source))
	for id, amount := range source {
		result[id] = amount
	}
	return result
}

func stringInt(value int) string {
	if value == 0 {
		return "0"
	}
	var buffer [20]byte
	position := len(buffer)
	for value > 0 {
		position--
		buffer[position] = byte('0' + value%10)
		value /= 10
	}
	return string(buffer[position:])
}
