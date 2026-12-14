import { useState } from 'react'
import { createRoot } from 'react-dom/client'

const { sets } = window.CANDY_DATA
const { getCandy, formatPrice, addSet } = window.CandyStore
const categories = { all: 'Все', berry: 'Ягодные', sour: 'Кислые', fruit: 'Фруктовые', kids: 'Детям' }
const sorts = {
  cheap: (a, b) => a.price - b.price,
  expensive: (a, b) => b.price - a.price,
  name: (a, b) => a.name.localeCompare(b.name, 'ru')
}
const storageKey = 'candy-favorites-v1'
const flavors = item => item.candies.map(id => getCandy(id).name).join(', ')
const toggle = (ids, id) => ids.includes(id) ? ids.filter(x => x !== id) : [...ids, id]

function readFavorites() {
  try {
    const ids = JSON.parse(localStorage.getItem(storageKey))
    if (Array.isArray(ids)) return sets.map(s => s.id).filter(id => ids.includes(id))
  } catch { /* Хранилище может быть отключено */ }
  return []
}

function Chip({ active, children, ...props }) {
  return <button className={'filter-chip' + (active ? ' filter-chip--active' : '')}
    aria-pressed={active} {...props}>{children}</button>
}

function Product({ item, favorite, onFavorite }) {
  const url = 'product.html?id=' + item.id
  return <article className="product-card" onClick={event => {
    if (!event.target.closest('button,a')) location.href = url
  }}>
    <a className="product-card__media" href={url} aria-label={'Подробнее о наборе «' + item.name + '»'}>
      <div className={'set-art set-art--' + item.tone}>
        <div className="set-art__tray">
          {item.candies.map((id, i) => <img key={id} src={getCandy(id).image} alt=""
            width="180" height="180" loading="lazy" className={'set-art__candy set-art__candy--' + (i + 1)} />)}
        </div>
      </div>
      <span className="product-card__badge">{item.badge}</span>
    </a>
    <div className="product-card__body">
      <p className="product-card__meta">{item.weight} г · {item.candies.length} вида</p>
      <h3 className="product-card__title"><a href={url}>{item.name}</a></h3>
      <p className="product-card__description">{item.description}</p>
      <a className="product-card__more" href={url}>Состав, вкусы и КБЖУ →</a>
      <div className="catalog-actions">
        <Chip active={favorite} onClick={onFavorite}>{favorite ? '♥ В избранном' : '♡ В избранное'}</Chip>
      </div>
      <div className="product-card__bottom">
        <div className="product-card__price-wrap">
          <strong className="product-card__price">{formatPrice(item.price)}</strong>
          {item.oldPrice && <s className="product-card__old-price">{formatPrice(item.oldPrice)}</s>}
        </div>
        <button className="button button--small button--primary" onClick={() => addSet(item.id, item.weight)}>В корзину</button>
      </div>
    </div>
  </article>
}

function Catalog() {
  const initial = new URLSearchParams(location.search).get('filter')
  const [category, setCategory] = useState(Object.hasOwn(categories, initial) ? initial : 'all')
  const [sort, setSort] = useState('popular')
  const [query, setQuery] = useState('')
  const [limit, setLimit] = useState('')
  const [onlySaved, setOnlySaved] = useState(false)
  const [saved, setSaved] = useState(readFavorites)
  const [warning, setWarning] = useState(false)

  function save(id) {
    const next = toggle(saved, id)
    setSaved(next)
    try {
      localStorage.setItem(storageKey, JSON.stringify(next))
      setWarning(false)
    } catch { setWarning(true) }
  }

  function choose(key) {
    setCategory(key)
    const url = new URL(location.href)
    if (key === 'all') url.searchParams.delete('filter')
    else url.searchParams.set('filter', key)
    history.replaceState(null, '', url)
  }

  function reset() {
    choose('all')
    setQuery('')
    setLimit('')
    setOnlySaved(false)
    setSort('popular')
  }

  const term = query.trim().toLowerCase()
  const items = sets.filter(item =>
    (category === 'all' || item.tags.includes(category)) &&
    (!onlySaved || saved.includes(item.id)) &&
    (limit === '' || item.price <= Number(limit)) &&
    [item.name, item.description, flavors(item)].some(value => value.toLowerCase().includes(term))
  )
  if (sorts[sort]) items.sort(sorts[sort])

  return <>
    <h2 className="sr-only" id="catalog-products-title">Наборы мармелада</h2>
    <div className="catalog-toolbar">
      <div className="filter-chips" role="group" aria-label="Фильтр наборов">
        {Object.entries(categories).map(([key, title]) =>
          <Chip key={key} active={category === key} onClick={() => choose(key)}>{title}</Chip>)}
      </div>
      <label className="sort-field">Сортировка
        <select value={sort} onChange={e => setSort(e.target.value)}>
          <option value="popular">Сначала популярные</option>
          <option value="cheap">Сначала дешевле</option>
          <option value="expensive">Сначала дороже</option>
          <option value="name">По названию</option>
        </select>
      </label>
    </div>
    <div className="catalog-actions">
      <input type="search" aria-label="Поиск по названию и составу" placeholder="Название или вкус" value={query} onChange={e => setQuery(e.target.value)} />
      <input type="number" min="0" aria-label="Цена до, ₽" placeholder="Цена до, ₽" value={limit} onChange={e => setLimit(e.target.value)} />
      <Chip active={onlySaved} onClick={() => setOnlySaved(!onlySaved)}>♥ Избранное ({saved.length})</Chip>
      <button className="filter-chip" onClick={reset}>Сбросить фильтры</button>
    </div>
    {warning && <p role="alert">Не удалось сохранить избранное в браузере.</p>}
    <p className="catalog-count" aria-live="polite">Показано наборов: {items.length}</p>
    {items.length ? <div className="product-grid" id="catalog-grid">
      {items.map(item => <Product key={item.id} item={item}
        favorite={saved.includes(item.id)}
        onFavorite={() => save(item.id)} />)}
    </div> : <div className="catalog-empty">
      <h2>Таких наборов пока нет</h2><p>Попробуй другой фильтр или собери собственный микс.</p>
      <a className="button button--primary" href="mix.html">Собрать микс</a>
    </div>}
  </>
}

createRoot(document.getElementById('catalog-root')).render(<Catalog />)
