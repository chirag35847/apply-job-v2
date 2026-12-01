import { useState } from 'react'

const NOVNC_URL = import.meta.env.VITE_NOVNC_URL || 'http://localhost:6080'

export default function LoginPanel({ loggedIn, onStartLogin, onRefreshStatus, checking }) {
  const [showBrowser, setShowBrowser] = useState(true)

  return (
    <div className="login-panel">
      {loggedIn ? (
        <div className="login-banner login-banner--ok">
          <span className="dot dot--green" />
          <span>Logged in to LinkedIn</span>
          <button className="btn btn--ghost" onClick={() => setShowBrowser((s) => !s)}>
            {showBrowser ? 'Hide browser' : 'Show browser'}
          </button>
          <button className="btn btn--ghost" onClick={onRefreshStatus} disabled={checking}>
            {checking ? 'Checking…' : 'Re-check'}
          </button>
        </div>
      ) : (
        <>
          <div className="login-banner login-banner--warn">
            <span className="dot dot--red" />
            <span>Not logged in to LinkedIn</span>
            <button className="btn btn--primary" onClick={onStartLogin}>
              Open login
            </button>
            <button className="btn btn--ghost" onClick={onRefreshStatus} disabled={checking}>
              {checking ? 'Checking…' : "I've logged in"}
            </button>
          </div>
          <p className="login-hint">
            Click <strong>Open login</strong>, then log in to LinkedIn yourself in the window
            below (this handles 2FA/captcha safely — your password never touches this app).
            Once you're on your feed, click <strong>I've logged in</strong>.
          </p>
        </>
      )}

      {showBrowser && (
        <iframe
          className="novnc-frame"
          title="LinkedIn browser (remote)"
          src={`${NOVNC_URL}/vnc.html?autoconnect=true&resize=scale&view_only=0`}
        />
      )}
    </div>
  )
}
