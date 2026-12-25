import { useEffect, useState } from 'react'
import './Trading.css'

type Market = 'BTC' | 'ETH'
type Side = 'BUY' | 'SELL'

type Trade = {
  id: number
  market: Market
  side: Side
  quantity: number
  price: number
  total: number
  time: string
}

const prices: Record<Market, number> = {
  BTC: 67250,
  ETH: 3490,
}

const initialBalances = {
  USDT: 25000,
  BTC: 0.18,
  ETH: 2.4,
}

type Balances = typeof initialBalances

type PaperAccount = {
  balances: Balances
  trades: Trade[]
}

const PAPER_STORAGE_KEY = 'agentshield.paper-trading.v1'

function loadPaperAccount(): PaperAccount {
  const fallback: PaperAccount = {
    balances: { ...initialBalances },
    trades: [],
  }

  try {
    const saved = window.localStorage.getItem(PAPER_STORAGE_KEY)
    if (!saved) return fallback

    const parsed = JSON.parse(saved) as Partial<PaperAccount>
    const balances = parsed.balances

    if (
      !balances ||
      typeof balances.USDT !== 'number' ||
      typeof balances.BTC !== 'number' ||
      typeof balances.ETH !== 'number' ||
      !Number.isFinite(balances.USDT) ||
      !Number.isFinite(balances.BTC) ||
      !Number.isFinite(balances.ETH) ||
      balances.USDT < 0 ||
      balances.BTC < 0 ||
      balances.ETH < 0 ||
      !Array.isArray(parsed.trades)
    ) {
      return fallback
    }

    const validTrades = parsed.trades.filter((trade): trade is Trade => {
      if (!trade || typeof trade !== 'object') return false

      return (
        typeof trade.id === 'number' &&
        Number.isFinite(trade.id) &&
        (trade.market === 'BTC' || trade.market === 'ETH') &&
        (trade.side === 'BUY' || trade.side === 'SELL') &&
        typeof trade.quantity === 'number' &&
        Number.isFinite(trade.quantity) &&
        trade.quantity > 0 &&
        typeof trade.price === 'number' &&
        Number.isFinite(trade.price) &&
        trade.price > 0 &&
        typeof trade.total === 'number' &&
        Number.isFinite(trade.total) &&
        trade.total > 0 &&
        typeof trade.time === 'string'
      )
    })

    return {
      balances: {
        USDT: balances.USDT,
        BTC: balances.BTC,
        ETH: balances.ETH,
      },
      trades: validTrades,
    }
  } catch {
    return fallback
  }
}

const chartPoints = '0,112 35,103 70,108 105,82 140,91 175,67 210,75 245,48 280,59 315,37 350,45 385,19 420,29 455,12'

function money(value: number) {
  return value.toLocaleString('en-US', {
    style: 'currency',
    currency: 'USD',
    maximumFractionDigits: 2,
  })
}

function Trading() {
  const [market, setMarket] = useState<Market>('BTC')
  const [side, setSide] = useState<Side>('BUY')
  const [orderValue, setOrderValue] = useState('500')
  const [balances, setBalances] = useState<Balances>(
    () => loadPaperAccount().balances
  )
  const [trades, setTrades] = useState<Trade[]>(
    () => loadPaperAccount().trades
  )
  const [notice, setNotice] = useState('')
  const [noticeError, setNoticeError] = useState(false)

  useEffect(() => {
    try {
      const account: PaperAccount = { balances, trades }
      window.localStorage.setItem(
        PAPER_STORAGE_KEY,
        JSON.stringify(account)
      )
    } catch {
      // The paper broker remains usable if browser storage is unavailable.
    }
  }, [balances, trades])

  const price = prices[market]
  const quantity = Number(orderValue) / price
  const portfolioValue =
    balances.USDT +
    balances.BTC * prices.BTC +
    balances.ETH * prices.ETH

  const changeMarket = (nextMarket: Market) => {
    if (nextMarket === market) return
    setMarket(nextMarket)
    setOrderValue('')
    setNotice('')
    setNoticeError(false)
  }

  const changeSide = (nextSide: Side) => {
    if (nextSide === side) return
    setSide(nextSide)
    setOrderValue('')
    setNotice('')
    setNoticeError(false)
  }

  const executeOrder = () => {
    const rawValue = orderValue.trim()
    const value = Number(rawValue)

    if (
      rawValue === '' ||
      !Number.isFinite(value) ||
      value <= 0
    ) {
      setNotice('Enter a valid amount greater than zero.')
      setNoticeError(true)
      return
    }

    const newQuantity = side === 'BUY' ? value / price : value
    const total = side === 'BUY' ? value : newQuantity * price

    if (
      !Number.isFinite(newQuantity) ||
      newQuantity <= 0 ||
      !Number.isFinite(total) ||
      total <= 0
    ) {
      setNotice('This order amount is outside the supported range.')
      setNoticeError(true)
      return
    }

    if (side === 'BUY' && value > balances.USDT) {
      setNotice('Insufficient simulated USDT balance.')
      setNoticeError(true)
      return
    }

    if (
      side === 'SELL' &&
      newQuantity > balances[market] + 1e-12
    ) {
      setNotice(`Insufficient simulated ${market} balance.`)
      setNoticeError(true)
      return
    }

    const updatedBalances: Balances = {
      ...balances,
      USDT: side === 'BUY'
        ? Math.max(0, balances.USDT - total)
        : balances.USDT + total,
      [market]: side === 'BUY'
        ? balances[market] + newQuantity
        : Math.max(0, balances[market] - newQuantity),
    }

    if (
      !Number.isFinite(updatedBalances.USDT) ||
      !Number.isFinite(updatedBalances[market]) ||
      updatedBalances.USDT < 0 ||
      updatedBalances[market] < 0
    ) {
      setNotice('Order rejected because the resulting balance is invalid.')
      setNoticeError(true)
      return
    }

    setBalances(updatedBalances)

    setTrades((current) => [{
      id: Date.now(),
      market,
      side,
      quantity: newQuantity,
      price,
      total,
      time: new Date().toLocaleTimeString(),
    }, ...current])

    setNotice(
      `${side} order simulated successfully: ${newQuantity.toFixed(8)} ${market}.`
    )
    setNoticeError(false)
  }

  const resetPaperAccount = () => {
    const confirmed = window.confirm(
      'Reset the paper account? This will restore the original simulated balances and permanently clear this browser’s paper trade history.'
    )

    if (!confirmed) return

    setBalances({ ...initialBalances })
    setTrades([])
    setOrderValue('500')
    setNotice('Paper account successfully reset to its original balances.')
    setNoticeError(false)
  }


  return (
    <div className="trading-workspace">
      <div className="trading-banner">
        <div>
          <span className="trading-kicker">PAPER TRADING ENVIRONMENT</span>
          <h2>Markets, without risking real funds.</h2>
          <p>Explore spot orders and test trading strategies using simulated balances.</p>
        </div>
        <span className="paper-badge"><i /> SIMULATION ACTIVE</span>
      </div>

      <div className="trading-metrics">
        <div className="trading-metric">
          <span>PORTFOLIO VALUE</span>
          <strong>{money(portfolioValue)}</strong>
          <small>Simulated account equity</small>
        </div>
        <div className="trading-metric">
          <span>AVAILABLE CASH</span>
          <strong>{money(balances.USDT)}</strong>
          <small>USDT paper balance</small>
        </div>
        <div className="trading-metric">
          <span>BTC HOLDINGS</span>
          <strong>{balances.BTC.toFixed(6)}</strong>
          <small>{money(balances.BTC * prices.BTC)} estimated value</small>
        </div>
        <div className="trading-metric">
          <span>ETH HOLDINGS</span>
          <strong>{balances.ETH.toFixed(4)}</strong>
          <small>{money(balances.ETH * prices.ETH)} estimated value</small>
        </div>
      </div>

      <div className="trading-layout">
        <section className="trading-panel market-panel">
          <div className="trading-panel-heading">
            <div>
              <h3>Market overview</h3>
              <p>Select a market to inspect its demo price.</p>
            </div>
            <span className="demo-data-label">DEMO DATA</span>
          </div>

          <div className="market-tabs">
            {(['BTC', 'ETH'] as Market[]).map((item) => (
              <button
                key={item}
                className={market === item ? 'market-tab active' : 'market-tab'}
                onClick={() => changeMarket(item)}
                aria-pressed={market === item}
              >
                <span className={`coin-icon ${item.toLowerCase()}`}>{item === 'BTC' ? '₿' : 'Ξ'}</span>
                <span>{item}<small>/ USDT</small></span>
              </button>
            ))}
          </div>

          <div className="market-price">
            <div>
              <span>{market}/USDT</span>
              <strong>{money(price)}</strong>
            </div>
            <span className="demo-change">Illustrative price</span>
          </div>

          <div className="chart-container">
            <div className="chart-labels">
              <span>DEMO PRICE MOVEMENT</span>
              <span>1D</span>
            </div>
            <svg viewBox="0 0 455 135" role="img" aria-label="Illustrative upward market price chart">
              <defs>
                <linearGradient id="tradingFill" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="#3985f5" stopOpacity=".28" />
                  <stop offset="100%" stopColor="#3985f5" stopOpacity="0" />
                </linearGradient>
              </defs>
              <path d={`M${chartPoints} L455,135 L0,135 Z`} fill="url(#tradingFill)" />
              <polyline points={chartPoints} fill="none" stroke="#4b9aff" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" />
            </svg>
            <div className="chart-times"><span>00:00</span><span>06:00</span><span>12:00</span><span>18:00</span><span>Now</span></div>
          </div>

          <div className="market-summary">
            <div><span>Market</span><strong>{market === 'BTC' ? 'Bitcoin' : 'Ethereum'}</strong></div>
            <div><span>Quote currency</span><strong>USDT</strong></div>
            <div><span>Execution</span><strong>Paper broker</strong></div>
          </div>
        </section>

        <section className="trading-panel order-panel">
          <div className="trading-panel-heading">
            <div>
              <h3>Place an order</h3>
              <p>Execute a simulated spot trade.</p>
            </div>
            <span className="order-symbol">{market}/USDT</span>
          </div>

          <div className="order-side-switch">
            <button
              type="button"
              className={side === 'BUY' ? 'buy active' : 'buy'}
              onClick={() => changeSide('BUY')}
              aria-pressed={side === 'BUY'}
            >
              Buy
            </button>
            <button
              type="button"
              className={side === 'SELL' ? 'sell active' : 'sell'}
              onClick={() => changeSide('SELL')}
              aria-pressed={side === 'SELL'}
            >
              Sell
            </button>
          </div>

          <label className="trading-field">
            <span>{side === 'BUY' ? 'Amount in USDT' : `Quantity in ${market}`}</span>
            <input
              type="number"
              min="0"
              step="any"
              value={orderValue}
              onChange={(event) => setOrderValue(event.target.value)}
              placeholder={side === 'BUY' ? '500' : '0.01'}
            />
          </label>

          <div className="order-detail"><span>Estimated price</span><strong>{money(price)}</strong></div>
          <div className="order-detail"><span>Estimated quantity</span><strong>{side === 'BUY' ? quantity.toFixed(8) : Number(orderValue || 0).toFixed(8)} {market}</strong></div>
          <div className="order-detail"><span>Estimated total</span><strong>{money(side === 'BUY' ? Number(orderValue || 0) : Number(orderValue || 0) * price)}</strong></div>
          <div className="order-detail"><span>Available {side === 'BUY' ? 'USDT' : market}</span><strong>{side === 'BUY' ? money(balances.USDT) : balances[market].toFixed(6)}</strong></div>

          <button className={`execute-order ${side.toLowerCase()}`} onClick={executeOrder}>
            {side === 'BUY' ? 'Simulate buy' : 'Simulate sell'} {market}
          </button>

          {notice && (
            <div
              className={noticeError ? 'trade-notice error' : 'trade-notice'}
              role={noticeError ? 'alert' : 'status'}
              aria-live={noticeError ? 'assertive' : 'polite'}
            >
              <span>{notice}</span>
              <button
                type="button"
                className="trade-notice-dismiss"
                aria-label="Dismiss notification"
                onClick={() => setNotice('')}
              >
                ×
              </button>
            </div>
          )}
          <p className="simulation-disclaimer">No real exchange order is submitted. No real cryptocurrency is bought or sold.</p>
        </section>
      </div>

      <section className="trading-panel portfolio-panel">
        <div className="trading-panel-heading">
          <div><h3>Portfolio allocation</h3><p>Your simulated asset balances.</p></div>
          <span className="demo-data-label">PAPER ACCOUNT</span>
        </div>
        {(['USDT', 'BTC', 'ETH'] as const).map((asset) => {
          const value = asset === 'USDT' ? balances.USDT : balances[asset] * prices[asset]
          const percentage = portfolioValue > 0 ? value / portfolioValue * 100 : 0
          return (
            <div className="portfolio-row" key={asset}>
              <div className="portfolio-asset"><strong>{asset}</strong><span>{asset === 'USDT' ? 'Tether' : asset === 'BTC' ? 'Bitcoin' : 'Ethereum'}</span></div>
              <div className="portfolio-bar"><i style={{ width: `${percentage}%` }} /></div>
              <div className="portfolio-amount"><strong>{asset === 'USDT' ? balances.USDT.toFixed(2) : balances[asset].toFixed(6)}</strong><small>{money(value)}</small></div>
            </div>
          )
        })}
      </section>

      <section className="trading-panel trade-history-panel">
        <div className="trading-panel-heading">
          <div><h3>Recent paper trades</h3><p>Orders simulated in this browser session.</p></div>
          <div className="trade-history-actions">
            <span className="trade-count">{trades.length} orders</span>
            <button
              type="button"
              className="reset-paper-account"
              onClick={resetPaperAccount}
            >
              Reset paper account
            </button>
          </div>
        </div>
        {trades.length === 0 ? (
          <div className="trading-empty">No paper trades yet. Place your first simulated order above.</div>
        ) : (
          <div className="trade-table-wrap">
            <table className="trade-table">
              <thead><tr><th>Market</th><th>Side</th><th>Quantity</th><th>Price</th><th>Total</th><th>Time</th></tr></thead>
              <tbody>
                {trades.map((trade) => (
                  <tr key={trade.id}>
                    <td>{trade.market}/USDT</td>
                    <td><span className={`trade-side ${trade.side.toLowerCase()}`}>{trade.side}</span></td>
                    <td>{trade.quantity.toFixed(8)}</td>
                    <td>{money(trade.price)}</td>
                    <td>{money(trade.total)}</td>
                    <td>{trade.time}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <div className="trading-footnote">
        <strong>Important:</strong> This is a local paper-trading demonstration. Prices are fixed illustrative values. Balances and orders are saved in this browser's local storage on this device. Clearing browser storage or using another browser may reset the paper account. This module is separate from AgentShield's on-chain uCNPY spending controls.
      </div>
    </div>
  )
}

export default Trading
