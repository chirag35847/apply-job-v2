import { useState } from 'react'

function LineRow({ change, onRetry, busy }) {
  const [instruction, setInstruction] = useState('')

  return (
    <div className="tailor-line">
      <div className="tailor-line__old">− {change.oldText}</div>
      <div className="tailor-line__new">+ {change.newText}</div>
      <div className="tailor-line__retry">
        <input
          className="input input--small-text"
          placeholder="Optional: tell it what to change instead…"
          value={instruction}
          onChange={(e) => setInstruction(e.target.value)}
          disabled={busy}
        />
        <button
          className="btn btn--ghost"
          disabled={busy}
          onClick={() => onRetry(change.line, instruction)}
        >
          {busy ? 'Retrying…' : instruction ? 'Retry with this' : 'Retry'}
        </button>
      </div>
    </div>
  )
}

export default function TailorReview({
  result,
  loading,
  busy,
  retryingLine,
  onRetryLine,
  onApprove,
  onSkip,
  onCancel,
}) {
  const [showPdf, setShowPdf] = useState(false)

  if (!loading && !result) return null

  return (
    <div className="apply-overlay">
      <div className="apply-modal tailor-modal">
        <h3 className="apply-modal__title">Tailor resume for this job?</h3>

        {loading ? (
          <p className="login-hint">Asking the local model for safe keyword matches against this job…</p>
        ) : (
          <>
            <p className="apply-modal__label">{result.summary}</p>

            {result.changes?.length > 0 ? (
              <div className="tailor-edits">
                <h4>Changed lines ({result.changes.length})</h4>
                {result.changes.map((c) => (
                  <LineRow
                    key={c.line}
                    change={c}
                    busy={busy || retryingLine === c.line}
                    onRetry={(line, instruction) => onRetryLine(line, instruction)}
                  />
                ))}
              </div>
            ) : (
              <p className="login-hint">
                No safe keyword changes found — your resume already matches well, or nothing in
                the JD maps onto it safely.
              </p>
            )}

            {result.rejected?.length > 0 && (
              <details className="tailor-rejected">
                <summary>{result.rejected.length} suggestion(s) skipped as unsafe/unverifiable</summary>
                {result.rejected.map((e, i) => (
                  <div key={i} className="tailor-edit tailor-edit--rejected">
                    <div>+ {e.newText}</div>
                    <div className="meta-text">{e.reason}</div>
                  </div>
                ))}
              </details>
            )}

            {result.compiled === false && (
              <div className="error-banner">
                The tailored resume didn't compile ({result.compileLog?.slice(-300) || 'unknown error'}). You can
                still apply with your original resume.
              </div>
            )}

            {result.pdfBase64 && (
              <div className="tailor-pdf-toggle">
                <button className="link-btn" onClick={() => setShowPdf((v) => !v)}>
                  {showPdf ? 'Hide PDF preview' : 'Show PDF preview'}
                </button>
                {showPdf && (
                  <iframe
                    className="tailor-pdf"
                    title="Tailored resume preview"
                    src={`data:application/pdf;base64,${result.pdfBase64}`}
                  />
                )}
              </div>
            )}
          </>
        )}

        <div className="apply-modal__actions">
          <button className="btn btn--ghost" onClick={onCancel} disabled={busy}>
            Cancel
          </button>
          <button className="btn btn--ghost" onClick={onSkip} disabled={busy || loading}>
            Apply with original resume
          </button>
          <button
            className="btn btn--primary"
            onClick={onApprove}
            disabled={busy || loading || !result?.compiled}
          >
            {busy ? 'Starting…' : 'Use tailored resume & Apply'}
          </button>
        </div>
      </div>
    </div>
  )
}
