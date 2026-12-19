import { useCallback, useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import './App.css'
import {
  signAgentShieldTransaction,
  type AgentShieldTransactionType,
  type SigningContext,
} from './lib/agentShieldTransactions'
import {
  unlockGoKeystore,
  type UnlockedWallet,
} from './lib/agentShieldWallet'

type Vault = {
  owner: string
  balance: number
  totalDeposited: number
  totalWithdrawn: number
}

type Allowance = {
  owner: string
  agent: string
  maxPerTx: number
  windowCap: number
  windowBlocks: number
  expiryHeight: number
  windowStart: number
  windowSpent: number
  totalSpent: number
  spendCount: number
}

type View = 'Overview' | 'Agents' | 'Vaults' | 'Activity' | 'Security'
type WalletRole = 'owner' | 'agent'

type WalletPanel = {
  role: WalletRole
  json: string
  filename: string
  password: string
  error: string
  busy: boolean
}

type TransactionResult = {
  type: string
  status: string
  response: string
  time: string
  hash?: string
  height?: number
}

const emptyPanel: WalletPanel = {
  role: 'owner',
  json: '',
  filename: '',
  password: '',
  error: '',
  busy: false,
}

const initialFields = {
  depositAmount: '100000',
  withdrawAmount: '10000',
  agentAddress: '',
  maxPerTx: '30000',
  windowCap: '50000',
  windowBlocks: '100',
  expiryHeight: '0',
  spendOwner: '',
  recipient: '',
  spendAmount: '10000',
}

function amount(value: number) {
  return new Intl.NumberFormat('en-US').format(value)
}

function shortAddress(value: string) {
  if (!value) return 'Not connected'
  return `${value.slice(0, 8)}...${value.slice(-6)}`
}

function numberField(value: string, label: string, allowZero = false): number {
  if (!/^\d+$/.test(value)) throw new Error(`${label} must be a whole number.`)
  const parsed = Number(value)
  if (!Number.isSafeInteger(parsed) || parsed < 0 || (!allowZero && parsed === 0)) {
    throw new Error(`${label} must be a valid ${allowZero ? 'non-negative' : 'positive'} safe integer.`)
  }
  return parsed
}

function addressField(value: string, label: string): string {
  const normalized = value.trim().replace(/^0x/i, '').toLowerCase()
  if (!/^[0-9a-f]{40}$/.test(normalized)) {
    throw new Error(`${label} must be a 40-character hexadecimal Canopy address.`)
  }
  return normalized
}

function App() {
  const [view, setView] = useState<View>('Overview')
  const [vaults, setVaults] = useState<Vault[]>([])
  const [allowances, setAllowances] = useState<Allowance[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [updated, setUpdated] = useState('')
  const [ownerAddress, setOwnerAddress] = useState('')
  const [agentAddress, setAgentAddress] = useState('')
  const ownerWallet = useRef<UnlockedWallet | null>(null)
  const agentWallet = useRef<UnlockedWallet | null>(null)
  const [walletPanel, setWalletPanel] = useState<WalletPanel | null>(null)
  const [fields, setFields] = useState(initialFields)
  const [formError, setFormError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [transactionResult, setTransactionResult] = useState<TransactionResult | null>(null)
  const [checkingTransaction, setCheckingTransaction] = useState(false)
  const [chainHeight, setChainHeight] = useState<number | null>(null)

  const loadData = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const [vaultResponse, allowanceResponse, contextResponse] = await Promise.all([
        fetch('/api/v1/vaults'),
        fetch('/api/v1/allowances'),
        fetch('/api/v1/context'),
      ])

      if (!vaultResponse.ok || !allowanceResponse.ok) {
        throw new Error('Unable to retrieve AgentShield blockchain data.')
      }

      const [vaultData, allowanceData] = await Promise.all([
        vaultResponse.json(),
        allowanceResponse.json(),
      ])

      setVaults(vaultData.vaults ?? [])
      setAllowances(allowanceData.allowances ?? [])

      if (contextResponse.ok) {
        const context = await contextResponse.json()
        setChainHeight(Number(context.height))
      }

      setUpdated(new Date().toLocaleTimeString())
    } catch {
      setError('Could not connect to the AgentShield API. Check the API, node and plugin.')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void loadData()
    }, 0)

    return () => window.clearTimeout(timer)
  }, [loadData])

  const updateField = (key: keyof typeof initialFields, value: string) => {
    setFields((current) => ({ ...current, [key]: value }))
  }

  const openWalletPanel = (role: WalletRole) => {
    setWalletPanel({ ...emptyPanel, role })
  }

  const importWallet = async () => {
    if (!walletPanel) return
    setWalletPanel((current) => current ? { ...current, busy: true, error: '' } : current)

    try {
      const wallet = await unlockGoKeystore(walletPanel.json, walletPanel.password)

      if (wallet.curveType !== 'bls12381') {
        throw new Error('This application currently requires a BLS12-381 Canopy keystore.')
      }

      if (walletPanel.role === 'owner') {
        ownerWallet.current = wallet
        setOwnerAddress(wallet.address)
      } else {
        agentWallet.current = wallet
        setAgentAddress(wallet.address)
      }

      setWalletPanel(null)
      setFormError('')
    } catch (cause) {
      const message = cause instanceof Error ? cause.message : 'Could not unlock keystore.'
      setWalletPanel((current) => current ? { ...current, busy: false, error: message } : current)
    }
  }

  const lockWallet = (role: WalletRole) => {
    if (role === 'owner') {
      ownerWallet.current = null
      setOwnerAddress('')
    } else {
      agentWallet.current = null
      setAgentAddress('')
    }
  }

  const refreshTransactionStatus = async () => {
    const hash = transactionResult?.hash
    if (!hash) return

    setCheckingTransaction(true)
    try {
      const response = await fetch('/api/v1/transactions/status', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ hash }),
      })
      const responseText = await response.text()

      if (response.status === 404) {
        setTransactionResult(current => current?.hash === hash
          ? { ...current, status: 'Not found yet', height: undefined, response: responseText.slice(0, 3000) }
          : current)
        return
      }

      if (!response.ok) {
        throw new Error(`Status lookup failed (HTTP ${response.status}): ${responseText.slice(0, 300)}`)
      }

      const result = JSON.parse(responseText) as {
        txHash?: unknown
        committed?: unknown
        height?: unknown
      }

      if (typeof result.txHash !== 'string' || result.txHash.toLowerCase() !== hash.toLowerCase()) {
        throw new Error('The node returned a different transaction hash.')
      }
      if (typeof result.committed !== 'boolean') {
        throw new Error('The node returned no committed status.')
      }

      const blockHeight = typeof result.height === 'number' && Number.isSafeInteger(result.height)
        ? result.height
        : undefined

      setTransactionResult(current => current?.hash === hash
        ? {
            ...current,
            status: result.committed ? 'Committed' : 'Pending',
            height: result.committed ? blockHeight : undefined,
            response: responseText.slice(0, 3000),
          }
        : current)
    } catch (cause) {
      setFormError(cause instanceof Error ? cause.message : 'Could not refresh transaction status.')
    } finally {
      setCheckingTransaction(false)
    }
  }

  const submitTransaction = async (
    type: AgentShieldTransactionType,
    message: Record<string, string | number>,
    signerRole: WalletRole,
    description: string,
  ) => {
    setFormError('')

    const wallet = signerRole === 'owner' ? ownerWallet.current : agentWallet.current
    if (!wallet) {
      setFormError(`Unlock the ${signerRole} wallet before submitting this transaction.`)
      return
    }

    if (!window.confirm(
      `Confirm ${description}?\n\nTransaction: ${type}\nSigner: ${wallet.address}\n\nThis will submit a signed transaction to your local AgentShield chain.`
    )) return

    setSubmitting(true)

    try {
      const contextResponse = await fetch('/api/v1/context')
      if (!contextResponse.ok) throw new Error('Could not retrieve current chain signing context.')

      const rawContext = await contextResponse.json()
      const context: SigningContext = {
        createdHeight: Number(rawContext.height),
        time: Number(rawContext.time),
        fee: Number(rawContext.fee),
        memo: '',
        networkID: Number(rawContext.networkID),
        chainID: Number(rawContext.chainID),
      }

      const signed = signAgentShieldTransaction(
        type,
        message,
        wallet.privateKeyHex,
        context,
      )

      const response = await fetch('/api/v1/transactions', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(signed),
      })

      const responseText = await response.text()

      if (!response.ok) {
        setTransactionResult({
          type,
          status: `Submission request failed (HTTP ${response.status})`,
          response: responseText.slice(0, 3000),
          time: new Date().toLocaleString(),
        })
        throw new Error(`Transaction submission failed: ${responseText.slice(0, 500)}`)
      }

      let returnedHash: unknown
      try {
        returnedHash = JSON.parse(responseText)
      } catch {
        setTransactionResult({
          type,
          status: 'Accepted by Canopy node; hash unavailable',
          response: responseText.slice(0, 3000),
          time: new Date().toLocaleString(),
        })
        throw new Error('Canopy accepted the request but returned an unreadable transaction hash.')
      }

      if (typeof returnedHash !== 'string' || !/^[0-9a-fA-F]{64}$/.test(returnedHash)) {
        setTransactionResult({
          type,
          status: 'Accepted by Canopy node; hash unavailable',
          response: responseText.slice(0, 3000),
          time: new Date().toLocaleString(),
        })
        throw new Error('Canopy returned an invalid transaction hash.')
      }

      setTransactionResult({
        type,
        status: 'Accepted by Canopy node; awaiting confirmation',
        hash: returnedHash,
        response: responseText.slice(0, 3000),
        time: new Date().toLocaleString(),
      })

      await loadData()
    } catch (cause) {
      setFormError(cause instanceof Error ? cause.message : 'Transaction submission failed.')
    } finally {
      setSubmitting(false)
    }
  }

  const handleDeposit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    try {
      const wallet = ownerWallet.current
      if (!wallet) throw new Error('Unlock the owner wallet first.')
      const value = numberField(fields.depositAmount, 'Deposit amount')
      void submitTransaction('deposit', {
        ownerAddress: wallet.address,
        amount: value,
      }, 'owner', `deposit ${amount(value)} uCNPY`)
    } catch (cause) {
      setFormError(cause instanceof Error ? cause.message : 'Invalid deposit details.')
    }
  }

  const handleWithdraw = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    try {
      const wallet = ownerWallet.current
      if (!wallet) throw new Error('Unlock the owner wallet first.')
      const value = numberField(fields.withdrawAmount, 'Withdrawal amount')
      void submitTransaction('withdraw', {
        ownerAddress: wallet.address,
        amount: value,
      }, 'owner', `withdraw ${amount(value)} uCNPY`)
    } catch (cause) {
      setFormError(cause instanceof Error ? cause.message : 'Invalid withdrawal details.')
    }
  }

  const handleAllowance = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    try {
      const wallet = ownerWallet.current
      if (!wallet) throw new Error('Unlock the owner wallet first.')
      const agent = addressField(fields.agentAddress, 'Agent address')
      const maxPerTx = numberField(fields.maxPerTx, 'Maximum per transaction')
      const windowCap = numberField(fields.windowCap, 'Window spending cap')
      const windowBlocks = numberField(fields.windowBlocks, 'Window blocks')
      const expiryHeight = numberField(fields.expiryHeight, 'Expiry height', true)
      if (maxPerTx > windowCap) throw new Error('Maximum per transaction cannot exceed the window cap.')

      void submitTransaction('set_allowance', {
        ownerAddress: wallet.address,
        agentAddress: agent,
        maxPerTx,
        windowCap,
        windowBlocks,
        expiryHeight,
      }, 'owner', `set spending permission for ${agent}`)
    } catch (cause) {
      setFormError(cause instanceof Error ? cause.message : 'Invalid allowance details.')
    }
  }

  const handleRevoke = (agent: string) => {
    const wallet = ownerWallet.current
    if (!wallet) {
      setFormError('Unlock the owner wallet to revoke an allowance.')
      return
    }
    void submitTransaction('revoke_allowance', {
      ownerAddress: wallet.address,
      agentAddress: agent,
    }, 'owner', `revoke permission for ${agent}`)
  }

  const handleSpend = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    try {
      const wallet = agentWallet.current
      if (!wallet) throw new Error('Unlock the agent wallet first.')
      const owner = addressField(fields.spendOwner, 'Vault owner address')
      const recipient = addressField(fields.recipient, 'Recipient address')
      const value = numberField(fields.spendAmount, 'Spend amount')

      void submitTransaction('agent_spend', {
        agentAddress: wallet.address,
        ownerAddress: owner,
        toAddress: recipient,
        amount: value,
      }, 'agent', `pay ${amount(value)} uCNPY to ${recipient}`)
    } catch (cause) {
      setFormError(cause instanceof Error ? cause.message : 'Invalid spending details.')
    }
  }

  const totalBalance = vaults.reduce((sum, vault) => sum + vault.balance, 0)
  const totalDeposited = vaults.reduce((sum, vault) => sum + vault.totalDeposited, 0)
  const totalSpent = allowances.reduce((sum, item) => sum + item.totalSpent, 0)
  const navigation: View[] = ['Overview', 'Agents', 'Vaults', 'Activity', 'Security']

  const field = (
    label: string,
    value: string,
    onChange: (next: string) => void,
    placeholder: string,
    type = 'number',
  ) => (
    <label className="workflow-field">
      <span>{label}</span>
      <input
        type={type}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={placeholder}
        min={type === 'number' ? '0' : undefined}
      />
    </label>
  )

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand">
          <div className="brand-mark">A</div>
          <div><strong>AGENTSHIELD</strong><span>SPENDING CONTROL</span></div>
        </div>

        <div className="nav-label">WORKSPACE</div>
        <nav>
          {navigation.map((item, index) => (
            <button
              key={item}
              className={`nav-item ${view === item ? 'active' : ''}`}
              onClick={() => { setView(item); setFormError('') }}
            >
              <span className="nav-icon">{['◈', '◎', '▣', '↗', '⬡'][index]}</span>
              {item}
              {item === 'Agents' && allowances.length > 0 && (
                <span className="nav-count">{allowances.length}</span>
              )}
            </button>
          ))}
        </nav>

        <div className="sidebar-bottom">
          <div className="security-note">
            <span className="status-dot" />
            <div><strong>Local chain workspace</strong><small>Canopy network</small></div>
          </div>
          <div className="sidebar-version">AGENTSHIELD · PHASE 12</div>
        </div>
      </aside>

      <main className="main-area">
        <header className="topbar">
          <div className="breadcrumb">Workspace <span>/</span> {view}</div>
          <div className="topbar-actions">
            <span className="network-status"><i /> {chainHeight === null ? 'Checking chain' : `Block ${amount(chainHeight)}`}</span>
            <button className="wallet-button" onClick={() => openWalletPanel('owner')}>
              {ownerAddress ? `Owner ${shortAddress(ownerAddress)}` : 'Connect owner'}
            </button>
            <button className="wallet-button secondary-wallet" onClick={() => openWalletPanel('agent')}>
              {agentAddress ? `Agent ${shortAddress(agentAddress)}` : 'Connect agent'}
            </button>
          </div>
        </header>

        {walletPanel && (
          <section className="wallet-import-panel">
            <div className="panel-heading">
              <div>
                <h2>Import {walletPanel.role} keystore</h2>
                <p>Unlock an encrypted Canopy BLS12-381 keystore locally.</p>
              </div>
              <button className="text-button" onClick={() => setWalletPanel(null)}>Close</button>
            </div>

            <label className="wallet-field">
              <span>Encrypted keystore JSON</span>
              <input
                type="file"
                accept=".json,application/json"
                onChange={(event) => {
                  const file = event.currentTarget.files?.[0]
                  if (!file) return
                  setWalletPanel((current) => current ? { ...current, filename: file.name, error: '' } : current)
                  void file.text().then((json) => {
                    setWalletPanel((current) => current ? { ...current, json } : current)
                  }).catch(() => {
                    setWalletPanel((current) => current ? { ...current, error: 'Could not read selected file.' } : current)
                  })
                }}
              />
              <small>{walletPanel.filename || 'Select a Canopy keystore JSON file.'}</small>
            </label>

            <label className="wallet-field">
              <span>Keystore password</span>
              <input
                type="password"
                autoComplete="off"
                value={walletPanel.password}
                onChange={(event) => setWalletPanel((current) => current ? { ...current, password: event.target.value } : current)}
                placeholder="Enter password"
              />
            </label>

            {walletPanel.error && <div className="error-banner">{walletPanel.error}</div>}

            <button
              className="refresh-button"
              onClick={() => void importWallet()}
              disabled={walletPanel.busy || !walletPanel.json || !walletPanel.password}
            >
              {walletPanel.busy ? 'Unlocking...' : `Unlock ${walletPanel.role} wallet`}
            </button>
            <p className="wallet-security-note">
              Private keys remain in browser memory and are never sent to the API.
              This is not a hardware-wallet or isolated signing environment.
            </p>
          </section>
        )}

        <section className="content">
          <div className="page-heading">
            <div>
              <div className="eyebrow">AGENT FINANCIAL CONTROL</div>
              <h1>{view}</h1>
              <p>Give an AI agent a budget, not your wallet.</p>
            </div>
            <button className="refresh-button" onClick={() => void loadData()} disabled={loading}>
              {loading ? 'Refreshing...' : 'Refresh data'}
            </button>
          </div>

          {error && <div className="error-banner">{error}</div>}
          {formError && <div className="error-banner">{formError}</div>}

          {view === 'Overview' && (
            <>
              <div className="metrics-grid">
                <Metric label="TOTAL VAULT BALANCE" value={amount(totalBalance)} detail="Available across tracked vaults" />
                <Metric label="TOTAL DEPOSITED" value={amount(totalDeposited)} detail="Cumulative vault deposits" />
                <Metric label="TOTAL AGENT SPENDING" value={amount(totalSpent)} detail="Recorded allowance spending" />
                <Metric label="ALLOWANCES" value={amount(allowances.length)} detail="Permissions returned by chain" />
              </div>

              <div className="section-grid">
                <section className="panel">
                  <div className="panel-heading"><div><h2>Vault overview</h2><p>On-chain vault balances</p></div></div>
                  {vaults.length === 0 ? <Empty>No vault records returned.</Empty> : vaults.map((vault) => (
                    <div className="data-row" key={vault.owner}>
                      <div><strong>{shortAddress(vault.owner)}</strong><small>Owner vault</small></div>
                      <strong>{amount(vault.balance)} <small>uCNPY</small></strong>
                    </div>
                  ))}
                </section>

                <section className="panel">
                  <div className="panel-heading"><div><h2>Allowance overview</h2><p>Current spending permissions</p></div></div>
                  {allowances.length === 0 ? <Empty>No allowance records returned.</Empty> : allowances.map((item) => (
                    <div className="data-row" key={`${item.owner}-${item.agent}`}>
                      <div><strong>{shortAddress(item.agent)}</strong><small>Agent identity</small></div>
                      <strong>{amount(item.windowCap)} <small>uCNPY cap</small></strong>
                    </div>
                  ))}
                </section>
              </div>
            </>
          )}

          {view === 'Vaults' && (
            <>
              <div className="section-grid">
                <section className="panel workflow-panel">
                  <div className="panel-heading"><div><h2>Deposit to vault</h2><p>Owner signs the deposit transaction.</p></div></div>
                  <form onSubmit={handleDeposit}>
                    {field('Amount (uCNPY)', fields.depositAmount, (v) => updateField('depositAmount', v), '100000')}
                    <button className="refresh-button" disabled={submitting || !ownerAddress}>Review and deposit</button>
                  </form>
                </section>

                <section className="panel workflow-panel">
                  <div className="panel-heading"><div><h2>Withdraw from vault</h2><p>Owner signs the withdrawal transaction.</p></div></div>
                  <form onSubmit={handleWithdraw}>
                    {field('Amount (uCNPY)', fields.withdrawAmount, (v) => updateField('withdrawAmount', v), '10000')}
                    <button className="refresh-button" disabled={submitting || !ownerAddress}>Review and withdraw</button>
                  </form>
                </section>
              </div>

              <section className="panel">
                <div className="panel-heading"><div><h2>Vault records</h2><p>Data queried from the AgentShield plugin.</p></div></div>
                {vaults.length === 0 ? <Empty>No vaults found.</Empty> : vaults.map((vault) => (
                  <div className="data-row" key={vault.owner}>
                    <div><strong>{shortAddress(vault.owner)}</strong><small>Deposited {amount(vault.totalDeposited)} · Withdrawn {amount(vault.totalWithdrawn)}</small></div>
                    <strong>{amount(vault.balance)} uCNPY</strong>
                  </div>
                ))}
              </section>
            </>
          )}

          {view === 'Agents' && (
            <>
              <div className="section-grid">
                <section className="panel workflow-panel">
                  <div className="panel-heading">
                    <div><h2>Create or update allowance</h2><p>The owner authorizes an agent address to spend within limits.</p></div>
                  </div>
                  <form onSubmit={handleAllowance}>
                    {field('Agent address', fields.agentAddress, (v) => updateField('agentAddress', v), '40-character address', 'text')}
                    {field('Maximum per transaction (uCNPY)', fields.maxPerTx, (v) => updateField('maxPerTx', v), '30000')}
                    {field('Window spending cap (uCNPY)', fields.windowCap, (v) => updateField('windowCap', v), '50000')}
                    {field('Window length (blocks)', fields.windowBlocks, (v) => updateField('windowBlocks', v), '100')}
                    {field('Expiry height (0 means no expiry)', fields.expiryHeight, (v) => updateField('expiryHeight', v), '0')}
                    <button className="refresh-button" disabled={submitting || !ownerAddress}>Review and authorize</button>
                  </form>
                  <p className="wallet-security-note">The agent address is its signing identity. Allowance creation provides spending permission. There is no separate registration transaction in the current contract.</p>
                </section>

                <section className="panel workflow-panel">
                  <div className="panel-heading"><div><h2>Agent payment</h2><p>The agent signs. The chain enforces the owner's allowance.</p></div></div>
                  <form onSubmit={handleSpend}>
                    {field('Vault owner address', fields.spendOwner, (v) => updateField('spendOwner', v), 'Owner address', 'text')}
                    {field('Recipient address', fields.recipient, (v) => updateField('recipient', v), 'Recipient address', 'text')}
                    {field('Amount (uCNPY)', fields.spendAmount, (v) => updateField('spendAmount', v), '10000')}
                    <button className="refresh-button" disabled={submitting || !agentAddress}>Review agent payment</button>
                  </form>
                </section>
              </div>

              <section className="panel">
                <div className="panel-heading"><div><h2>Current allowances</h2><p>Revoke a permission with the owner wallet.</p></div></div>
                {allowances.length === 0 ? <Empty>No allowance records found.</Empty> : allowances.map((item) => (
                  <div className="data-row allowance-row" key={`${item.owner}-${item.agent}`}>
                    <div>
                      <strong>{shortAddress(item.agent)}</strong>
                      <small>Owner {shortAddress(item.owner)} · {amount(item.totalSpent)} spent · {item.spendCount} payments</small>
                      <small>Per transaction {amount(item.maxPerTx)} · Window cap {amount(item.windowCap)} · {item.windowBlocks} blocks</small>
                    </div>
                    <button className="danger-button" onClick={() => handleRevoke(item.agent)} disabled={submitting || !ownerAddress}>Revoke</button>
                  </div>
                ))}
              </section>
            </>
          )}

          {view === 'Activity' && (
            <>
              <section className="panel">
                <div className="panel-heading"><div><h2>Latest submission in this session</h2><p>This is the browser's latest API response, not a complete chain transaction history.</p></div></div>
                {!transactionResult ? <Empty>No transaction submitted from this browser session.</Empty> : (
                  <div className="transaction-result">
                    <div className="data-row"><strong>{transactionResult.type}</strong><span>{transactionResult.status}</span></div>
                    {transactionResult.hash && (
                      <div className="data-row">
                        <div>
                          <strong>Transaction hash</strong>
                          <small style={{ overflowWrap: 'anywhere' }}>{transactionResult.hash}</small>
                        </div>
                        <button
                          className="refresh-button"
                          onClick={refreshTransactionStatus}
                          disabled={checkingTransaction}
                        >
                          {checkingTransaction ? 'Checking...' : 'Refresh status'}
                        </button>
                      </div>
                    )}
                    {transactionResult.height !== undefined && (
                      <small>Committed at block height {transactionResult.height}</small>
                    )}
                    <small>{transactionResult.time}</small>
                    <pre>{transactionResult.response}</pre>
                  </div>
                )}
              </section>
              <section className="panel">
                <div className="panel-heading"><div><h2>Allowance activity counters</h2><p>Aggregate spending counters returned by the contract.</p></div></div>
                {allowances.map((item) => (
                  <div className="data-row" key={`${item.owner}-${item.agent}`}>
                    <div><strong>{shortAddress(item.agent)}</strong><small>Window spent {amount(item.windowSpent)} · Total spent {amount(item.totalSpent)}</small></div>
                    <strong>{item.spendCount} payments</strong>
                  </div>
                ))}
                {allowances.length === 0 && <Empty>No allowance counters available.</Empty>}
              </section>
            </>
          )}

          {view === 'Security' && (
            <section className="panel security-panel">
              <div className="panel-heading"><div><h2>Wallet and signing security</h2><p>Owner and agent keys have separate responsibilities.</p></div></div>

              <div className="data-row">
                <div><strong>Owner wallet</strong><small>{ownerAddress ? shortAddress(ownerAddress) : 'Not unlocked'}</small></div>
                {ownerAddress ? <button className="danger-button" onClick={() => lockWallet('owner')}>Lock owner</button> : <button className="refresh-button" onClick={() => openWalletPanel('owner')}>Unlock owner</button>}
              </div>

              <div className="data-row">
                <div><strong>Agent wallet</strong><small>{agentAddress ? shortAddress(agentAddress) : 'Not unlocked'}</small></div>
                {agentAddress ? <button className="danger-button" onClick={() => lockWallet('agent')}>Lock agent</button> : <button className="refresh-button" onClick={() => openWalletPanel('agent')}>Unlock agent</button>}
              </div>

              <div className="security-list">
                <p><strong>Local signing:</strong> private keys are used in browser memory and are not sent to the Go API.</p>
                <p><strong>Owner authority:</strong> owner key signs deposits, withdrawals, allowance changes and revocations.</p>
                <p><strong>Agent authority:</strong> agent key signs payments. The contract remains responsible for enforcing allowance limits.</p>
                <p><strong>Transaction relay:</strong> the API receives signed transaction data only. It does not receive keystore passwords or private keys.</p>
                <p><strong>Browser limitation:</strong> this is not a hardware wallet or isolated signing environment. A compromised browser or malicious extension may access page memory.</p>
                <p><strong>Verification:</strong> a successful HTTP response means the plugin accepted the request response. It does not by itself prove final block inclusion.</p>
              </div>
            </section>
          )}

          <div className="page-footnote">
            {updated ? `Last refreshed ${updated}.` : 'Waiting for chain data.'}
            {' '}Amounts are in uCNPY. Always verify the chain state after submitting a transaction.
          </div>
        </section>
      </main>
    </div>
  )
}

function Metric({ label, value, detail }: { label: string; value: string; detail: string }) {
  return (
    <div className="metric-card">
      <span>{label}</span>
      <strong>{value}</strong>
      <small>{detail}</small>
    </div>
  )
}

function Empty({ children }: { children: React.ReactNode }) {
  return <div className="empty-state">{children}</div>
}

export default App
