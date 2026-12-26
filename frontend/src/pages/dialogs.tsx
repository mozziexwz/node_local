import {ReactNode, useEffect, useState} from 'react'
import {api, DDOptions, errorText, itemKind, keyType, kindLabels, minDDPassword, Probe, RelayRow, SecretKind, Server, TaskEvent, TaskKind, maxRelayRateMbps, validRelayRate} from '../api'
import {Banner, Dialog, Spinner} from '../components'

// ServerDialog adds a server (reading and trusting its host key) or edits
// one's remark, SSH port and login method.
export function ServerDialog(props: {server?: Server, onClose: () => void, onSaved: (s: Server) => void}) {
    const editing = props.server
    const [host, setHost] = useState(editing?.host ?? '')
    const [port, setPort] = useState(String(editing?.port ?? 22))
    const [name, setName] = useState(editing?.name ?? '')
    const [auth, setAuth] = useState<'password' | 'key'>(editing?.authMethod ?? 'password')
    const [keyPath, setKeyPath] = useState(editing?.keyPath ?? '')
    const [probe, setProbe] = useState<Probe | null>(null)
    const [busy, setBusy] = useState<'' | 'probe' | 'save'>('')
    const [error, setError] = useState('')

    // A host key read for one address says nothing about another.
    const changeAddress = (h: string, p: string) => {
        setHost(h)
        setPort(p)
        setProbe(null)
    }

    const read = async () => {
        setBusy('probe')
        setError('')
        try {
            setProbe(await api.probeHost(host.trim(), Number(port)))
        } catch (e) {
            setError(errorText(e))
        } finally {
            setBusy('')
        }
    }

    const pick = async () => {
        try {
            const path = await api.pickKeyFile()
            if (path) setKeyPath(path)
        } catch (e) {
            setError(errorText(e))
        }
    }

    const save = async () => {
        setBusy('save')
        setError('')
        const input = {
            name: name.trim(), host: host.trim(), port: Number(port), authMethod: auth, keyPath: auth === 'key' ? keyPath : '',
            fingerprint: probe?.fingerprint ?? editing?.fingerprint ?? '', algorithm: probe?.algorithm ?? editing?.algorithm ?? '',
        }
        try {
            props.onSaved(editing ? await api.updateServer(editing.id, input) : await api.addServer(input))
        } catch (e) {
            setError(errorText(e))
            setBusy('')
        }
    }

    const actions = editing ? <>
        <button onClick={props.onClose} disabled={busy !== ''}>取消</button>
        <button className="primary" onClick={save} disabled={busy !== ''}>{busy === 'save' && <Spinner/>}保存</button>
    </> : !probe ? <>
        <button onClick={props.onClose} disabled={busy !== ''}>取消</button>
        <button className="primary" onClick={read} disabled={busy !== '' || !host.trim()}>{busy === 'probe' && <Spinner/>}读取指纹</button>
    </> : <>
        <button className="left" onClick={read} disabled={busy !== ''}>{busy === 'probe' && <Spinner/>}重新读取</button>
        <button onClick={props.onClose} disabled={busy !== ''}>取消</button>
        <button className="primary" onClick={save} disabled={busy !== ''}>{busy === 'save' && <Spinner/>}信任并保存</button>
    </>

    return (
        <Dialog title={editing ? `编辑 ${editing.label}` : '添加服务器'} onClose={props.onClose} busy={busy !== ''} actions={actions}>
            <div className="form-grid">
                <label htmlFor="sv-host">服务器 IP</label>
                <input id="sv-host" value={host} disabled={!!editing} autoFocus={!editing} placeholder="VPS 的公网 IP"
                       onChange={e => changeAddress(e.target.value, port)}/>
                <label htmlFor="sv-port">SSH 端口</label>
                <div className="with">
                    <input id="sv-port" value={port} style={{width: 80}} inputMode="numeric"
                           onChange={e => changeAddress(host, e.target.value.replace(/\D/g, ''))}/>
                    <span className="hint">登录用户固定为 root</span>
                </div>
                <label htmlFor="sv-name">备注</label>
                <input id="sv-name" value={name} maxLength={30} placeholder="可不填，例如“洛杉矶节点”" onChange={e => setName(e.target.value)}/>
                <label>登录方式</label>
                <div className="with">
                    <span className="segmented">
                        <button className={auth === 'password' ? 'on' : ''} onClick={() => setAuth('password')}>密码</button>
                        <button className={auth === 'key' ? 'on' : ''} onClick={() => setAuth('key')}>私钥文件</button>
                    </span>
                    <span className="hint">{auth === 'password' ? '密码每次操作时再输入' : '只记文件位置，不复制私钥'}</span>
                </div>
                {auth === 'key' && <>
                    <label>私钥文件</label>
                    <div className="with">
                        <input className="grow" value={keyPath} readOnly placeholder="OpenSSH 格式的私钥文件"/>
                        <button onClick={pick}>选择…</button>
                    </div>
                </>}
            </div>
            {!editing && !probe && <p className="hint">先读取指纹：程序只和服务器握手，不登录，也不需要密码。</p>}
            {probe && (
                <div className="fp-box">
                    <span className="label">服务器指纹（{keyType(probe.algorithm)}）</span>
                    <span className="fp">{probe.fingerprint}</span>
                    <span className="small">首次连接无法排除中间人攻击。服务商控制台能看到 SSH 指纹的话，先核对一致。保存后指纹一旦变化，本程序会拒绝连接。</span>
                </div>
            )}
            {error && <Banner kind="error">{error}</Banner>}
        </Dialog>
    )
}

const startLabels: Partial<Record<TaskKind, string>> = {
    deploy: '开始部署', upgrade: '开始升级', fetch: '取回配置', status: '刷新状态', 'uninstall-preview': '读取卸载清单',
}

// SecretDialog asks for the root password or the key's passphrase for one
// operation and starts it.
export function SecretDialog(props: {server: Server, kind: TaskKind, need: SecretKind, onClose: () => void}) {
    const {server, kind, need} = props
    const [value, setValue] = useState('')
    const [show, setShow] = useState(false)
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')
    const redeploy = kind === 'deploy' && !!server.node?.installed
    const what = need === 'password' ? 'root 密码' : '私钥口令'

    const submit = async () => {
        if (!value || busy) return
        setBusy(true)
        setError('')
        try {
            await api.startTask(kind, server.id, need === 'password' ? value : '', need === 'passphrase' ? value : '')
            props.onClose()
        } catch (e) {
            setError(errorText(e))
            setBusy(false)
        }
    }

    return (
        <Dialog title={`${redeploy ? '重新部署' : kindLabels[kind]}：输入${what}`} width={410} busy={busy} onClose={props.onClose} actions={<>
            <button onClick={props.onClose} disabled={busy}>取消</button>
            <button className={redeploy ? 'danger' : 'primary'} onClick={submit} disabled={busy || !value}>
                {busy && <Spinner/>}{redeploy ? '重新部署' : startLabels[kind]}
            </button>
        </>}>
            <p>连接 <b>{server.label}</b>（{server.host}:{server.port}），主机指纹已核对。</p>
            <div className="pw">
                <input type={show ? 'text' : 'password'} value={value} autoFocus aria-label={what}
                       onChange={e => setValue(e.target.value)} onKeyDown={e => e.key === 'Enter' && submit()}/>
                <button onClick={() => setShow(!show)}>{show ? '隐藏' : '显示'}</button>
            </div>
            {redeploy && <Banner kind="warn">这台服务器上已经有节点。重新部署会生成新配置，{server.configFile || '旧配置'} 等旧配置会立即失效。</Banner>}
            {error && <Banner kind="error">{error}</Banner>}
            <p className="hint">只用于这一次操作，用完即从内存清除，不写入硬盘或日志。</p>
        </Dialog>
    )
}

// FingerprintDialog reads the host key again and replaces the trusted one
// after the user has checked why it changed.
export function FingerprintDialog(props: {server: Server, onClose: () => void, onReplaced: () => void}) {
    const {server} = props
    const [probe, setProbe] = useState<Probe | null>(null)
    const [busy, setBusy] = useState(true)
    const [error, setError] = useState('')

    useEffect(() => {
        api.probeHost(server.host, server.port).then(setProbe).catch(e => setError(errorText(e))).finally(() => setBusy(false))
    }, [server])

    const same = probe?.fingerprint === server.fingerprint
    const replace = async () => {
        if (!probe) return
        setBusy(true)
        try {
            await api.replaceFingerprint(server.id, probe.fingerprint, probe.algorithm)
            props.onReplaced()
        } catch (e) {
            setError(errorText(e))
            setBusy(false)
        }
    }

    return (
        <Dialog title="重新读取服务器指纹" width={480} busy={busy} onClose={props.onClose} actions={<>
            <button onClick={props.onClose} disabled={busy}>取消</button>
            <button className="danger" onClick={replace} disabled={busy || !probe || same}>确认替换</button>
        </>}>
            <dl className="facts">
                <dt>原来的指纹</dt><dd className="fp">{server.fingerprint}</dd>
                <dt>现在的指纹</dt><dd className="fp">{busy && !probe ? <Spinner/> : probe ? `${probe.fingerprint}（${keyType(probe.algorithm)}）` : '—'}</dd>
            </dl>
            {same && <Banner kind="info">指纹没有变化，不需要替换。</Banner>}
            {probe && !same && (
                <Banner kind="warn">指纹变化通常是因为重装了系统或换了机器。如果你没有做过这些事，可能有人在冒充这台服务器，请不要替换，先在服务商控制台核实。</Banner>
            )}
            {error && <Banner kind="error">{error}</Banner>}
        </Dialog>
    )
}

// DDDialog collects a reinstall's options and the current login in one go,
// and starts it once the user confirms the erase. inbound is how many relays
// on other servers forward to this one.
export function DDDialog(props: {server: Server, need: SecretKind, inbound: number, onClose: () => void}) {
    const {server, need, inbound} = props
    const keyLogin = server.authMethod === 'key'
    const [portMode, setPortMode] = useState<'keep' | 'new'>('keep')
    const [newPort, setNewPort] = useState('')
    // Password login: keep or replace the root password. Key login: keep the
    // key, or switch to a root password (the script cannot set both).
    const [passwordMode, setPasswordMode] = useState<'keep' | 'new'>('keep')
    const [loginMode, setLoginMode] = useState<'key' | 'password'>('key')
    const [password, setPassword] = useState('')
    const [again, setAgain] = useState('')
    const [secret, setSecret] = useState('')
    const [show, setShow] = useState(false)
    const [ack, setAck] = useState(false)
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')

    const port = Number(newPort)
    const portOK = portMode === 'keep' || (Number.isInteger(port) && port >= 1 && port <= 65535)
    const changesPort = portMode === 'new' && portOK && port !== server.port
    const newPassword = keyLogin ? loginMode === 'password' : passwordMode === 'new'
    const passwordProblem = !newPassword ? ''
        : [...password].length < minDDPassword ? `新的 root 密码至少 ${minDDPassword} 位`
            : /[\r\n]/.test(password) ? '新的 root 密码不能换行'
                : password !== again ? '两次输入的新密码不一样' : ''
    const ready = ack && portOK && passwordProblem === '' && (need === '' || secret !== '')
    const what = need === 'password' ? '当前密码' : '私钥口令'
    const old = !!server.node?.installed || (server.relays?.count ?? 0) > 0

    const submit = async () => {
        if (!ready || busy) return
        setBusy(true)
        setError('')
        const dd: DDOptions = {
            confirmErase: true,
            portMode: changesPort ? 'new' : 'keep',
            newPort: changesPort ? port : undefined,
            passwordMode: newPassword ? 'new' : 'keep',
            newPassword: newPassword ? password : undefined,
            loginMode: keyLogin ? loginMode : undefined,
        }
        try {
            await api.startTask('dd', server.id, need === 'password' ? secret : '', need === 'passphrase' ? secret : '', {dd})
            props.onClose()
        } catch (e) {
            setError(errorText(e))
            setBusy(false)
        }
    }

    const field = (value: string, set: (v: string) => void, label: string, autoFocus = false) => (
        <input type={show ? 'text' : 'password'} value={value} aria-label={label} autoFocus={autoFocus}
               onChange={e => set(e.target.value)} onKeyDown={e => e.key === 'Enter' && submit()}/>
    )

    return (
        <Dialog title={`DD 重装 · ${server.label}`} width={520} busy={busy} onClose={props.onClose} actions={<>
            <button className="left" onClick={() => setShow(!show)}>{show ? '隐藏' : '显示'}输入</button>
            <button onClick={props.onClose} disabled={busy}>取消</button>
            <button className="danger" onClick={submit} disabled={busy || !ready}>{busy && <Spinner/>}确认开始 DD</button>
        </>}>
            <div className="form-grid dd">
                <label>目标系统</label>
                <div className="with"><b>Debian 12</b><span className="hint">固定版本，重装后可以直接部署节点</span></div>
                <label>SSH 端口</label>
                <div className="with">
                    <span className="segmented">
                        <button className={portMode === 'keep' ? 'on' : ''} onClick={() => setPortMode('keep')}>保持 {server.port}</button>
                        <button className={portMode === 'new' ? 'on' : ''} onClick={() => setPortMode('new')}>改用新端口</button>
                    </span>
                    {portMode === 'new' && <input value={newPort} style={{width: 80}} inputMode="numeric" placeholder="1–65535" aria-label="新的 SSH 端口"
                                                  onChange={e => setNewPort(e.target.value.replace(/\D/g, ''))}/>}
                </div>
                <label>重装后登录</label>
                {keyLogin ? (
                    <div className="with">
                        <span className="segmented">
                            <button className={loginMode === 'key' ? 'on' : ''} onClick={() => setLoginMode('key')}>继续用当前私钥</button>
                            <button className={loginMode === 'password' ? 'on' : ''} onClick={() => setLoginMode('password')}>改用密码登录</button>
                        </span>
                        <span className="hint">{loginMode === 'key' ? '只写入公钥，不设 root 密码' : '新系统不再接受这把私钥'}</span>
                    </div>
                ) : (
                    <div className="with">
                        <span className="segmented">
                            <button className={passwordMode === 'keep' ? 'on' : ''} onClick={() => setPasswordMode('keep')}>保持当前 root 密码</button>
                            <button className={passwordMode === 'new' ? 'on' : ''} onClick={() => setPasswordMode('new')}>设置新 root 密码</button>
                        </span>
                    </div>
                )}
                {newPassword && <>
                    <label>新 root 密码</label>
                    {field(password, setPassword, '新的 root 密码')}
                    <label>再输一次</label>
                    {field(again, setAgain, '再输一次新的 root 密码')}
                </>}
                {need !== '' && <>
                    <label>{what}</label>
                    {field(secret, setSecret, what, true)}
                </>}
            </div>
            {newPassword && <p className="hint">至少 {minDDPassword} 位。本程序不保存密码，请自己记好；输错只能去服务商控制台重置。{passwordProblem && (password || again) && <span className="warn-text"> {passwordProblem}。</span>}</p>}
            {changesPort && <Banner kind="warn">请先在服务商安全组和防火墙里放行 TCP {port}，否则重装后连不上。</Banner>}
            <Banner kind="error">
                DD 重装会清空服务器原有的全部系统和数据，操作前请先备份。提交后请等待 15 分钟以上，再重新读取指纹并部署 MSBOOST。
                {old && <><br/>这台服务器上已有节点或中转，重装后旧配置和中转都会立即失效。</>}
                {inbound > 0 && <><br/>其他服务器上有 {inbound} 条本程序建的中转指向这台服务器，也会失效。</>}
            </Banner>
            <label className="ack">
                <input type="checkbox" checked={ack} onChange={e => setAck(e.target.checked)}/>
                <span>我已备份重要数据，并理解重装会清空原系统和数据</span>
            </label>
            {error && <Banner kind="error">{error}</Banner>}
        </Dialog>
    )
}

// UninstallDialog shows what the preview found and confirms the removal.
export function UninstallDialog(props: {server: Server, task: TaskEvent, onClose: () => void}) {
    const items = props.task.outcome?.items ?? []
    const relay = props.task.kind === 'relay-uninstall-preview'
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')

    const cancel = () => {
        api.discardUninstall(props.task.id)
        props.onClose()
    }
    const confirm = async () => {
        setBusy(true)
        try {
            await api.confirmUninstall(props.task.id)
        } catch (e) {
            setError(errorText(e))
            setBusy(false)
        }
    }

    return (
        <Dialog title={relay ? `卸载 ${props.server.label} 上的全部中转` : `卸载 ${props.server.label} 上的节点`} width={500} busy={busy} onClose={cancel} actions={<>
            <button autoFocus onClick={cancel} disabled={busy}>取消</button>
            <button className="danger" onClick={confirm} disabled={busy}>{busy && <Spinner/>}确认卸载</button>
        </>}>
            <p>将删除以下 {items.length} 项：</p>
            <ul className="paths">
                {items.map(i => <li key={i.kind + i.path}><span className="k">{itemKind(i.kind)}</span>{i.path}</li>)}
            </ul>
            <Banner kind="warn">{relay
                ? '卸载后，这台服务器上的中转全部断开，包括网站建的和给朋友的；经过它们的配置都会失效。节点、系统和其他软件不受影响。'
                : '卸载后，这台节点的所有配置文件都会失效。系统、其他软件和不是本程序加的防火墙规则不受影响。'}</Banner>
            {error && <Banner kind="error">{error}</Banner>}
        </Dialog>
    )
}

// CredentialRequest asks for one server's root password or key passphrase.
export interface CredentialRequest {
    server: Server
    need: SecretKind
    role?: string // e.g. "中转服务器", "前置机"
}

// CredentialsDialog collects the secrets an operation needs, one per server,
// and hands them to onSubmit in order.
export function CredentialsDialog(props: {
    title: string
    requests: CredentialRequest[]
    confirm: string
    warning?: ReactNode
    remembered?: boolean // kept for relay management, see tasks.sessionWindow
    onClose: () => void
    onSubmit: (values: string[]) => Promise<void>
}) {
    const [values, setValues] = useState(props.requests.map(() => ''))
    const [show, setShow] = useState(false)
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')
    const ready = values.every(v => v !== '')

    const submit = async () => {
        if (!ready || busy) return
        setBusy(true)
        setError('')
        try {
            await props.onSubmit(values)
            props.onClose()
        } catch (e) {
            setError(errorText(e))
            setBusy(false)
        }
    }

    return (
        <Dialog title={props.title} width={440} busy={busy} onClose={props.onClose} actions={<>
            <button className="left" onClick={() => setShow(!show)}>{show ? '隐藏' : '显示'}输入</button>
            <button onClick={props.onClose} disabled={busy}>取消</button>
            <button className="primary" onClick={submit} disabled={busy || !ready}>{busy && <Spinner/>}{props.confirm}</button>
        </>}>
            {props.requests.map((r, i) => (
                <label key={r.server.id} className="cred">
                    <span>{r.role && <b>{r.role} · </b>}{r.server.label}（{r.server.host}）的{r.need === 'password' ? ' root 密码' : '私钥口令'}</span>
                    <input type={show ? 'text' : 'password'} value={values[i]} autoFocus={i === 0}
                           onChange={e => setValues(v => v.map((old, j) => j === i ? e.target.value : old))}
                           onKeyDown={e => e.key === 'Enter' && submit()}/>
                </label>
            ))}
            {props.warning}
            {error && <Banner kind="error">{error}</Banner>}
            <p className="hint">{props.remembered
                ? '只保存在内存里，10 分钟内管理这台服务器的中转不用再输；不写入硬盘或日志，关闭程序即清除。'
                : '只用于这一次操作，用完即从内存清除，不写入硬盘或日志。'}</p>
        </Dialog>
    )
}

// RateDialog changes one relay's bandwidth.
export function RateDialog(props: {row: RelayRow, onClose: () => void, onSubmit: (mbps: number) => Promise<void>}) {
    const [rate, setRate] = useState(String(props.row.rateMbps || 5))
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')
    const n = Number(rate)
    const valid = validRelayRate(rate)
    const submit = async () => {
        if (!valid || busy) return
        setBusy(true)
        try {
            await props.onSubmit(n)
            props.onClose()
        } catch (e) {
            setError(errorText(e))
            setBusy(false)
        }
    }
    return (
        <Dialog title={`修改带宽 · 端口 ${props.row.port}`} width={360} busy={busy} onClose={props.onClose} actions={<>
            <button onClick={props.onClose} disabled={busy}>取消</button>
            <button className="primary" onClick={submit} disabled={busy || !valid}>{busy && <Spinner/>}保存</button>
        </>}>
            <div className="with">
                <input aria-label="带宽（Mbps）" value={rate} autoFocus style={{width: 70}} inputMode="numeric"
                       onChange={e => setRate(e.target.value)} onKeyDown={e => e.key === 'Enter' && submit()}/>
                <span className="muted">Mbps，上下行各，1–{maxRelayRateMbps}</span>
            </div>
            <p className="hint">改带宽会重启这条中转，正在用它的连接可能会断开几秒。</p>
            {error && <Banner kind="error">{error}</Banner>}
        </Dialog>
    )
}
