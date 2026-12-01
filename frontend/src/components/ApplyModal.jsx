import { useState, useEffect } from 'react'

const STATUS_COPY = {
  ready_to_submit: {
    tone: 'ok',
    title: 'Ready to submit',
    body: 'Every question is filled in. Switch to the browser panel above to review the application and click Submit yourself — this tool never submits it for you.',
  },
  not_easy_apply: {
    tone: 'warn',
    title: "Not an Easy Apply job",
    body: null, // uses status.message
  },
  error: {
    tone: 'warn',
    title: 'Something went wrong',
    body: null,
  },
}

export default function ApplyModal({ status, busy, onAnswer, onDismiss, onCancelApplication }) {
  const [value, setValue] = useState('')
  const [save, setSave] = useState(true)

  // Reset on every new status object (a fresh API response), not just when
  // the question key changes — two different applications can legitimately
  // ask an identically-worded question, and a stale typed-in value from a
  // previous one shouldn't silently carry over and look pre-filled.
  useEffect(() => {
    setValue('')
    setSave(true)
  }, [status])

  if (!status) return null

  if (status.status === 'needs_answer') {
    const q = status.question
    return (
      <div className="apply-overlay">
        <div className="apply-modal">
          <h3 className="apply-modal__title">One more question</h3>
          <p className="apply-modal__label">{q.label}</p>

          {(q.fieldType === 'text' || q.fieldType === 'numeric' || q.fieldType === 'textarea') && (
            <input
              className="input"
              type={q.fieldType === 'numeric' ? 'number' : 'text'}
              autoFocus
              value={value}
              onChange={(e) => setValue(e.target.value)}
              placeholder="Your answer"
            />
          )}

          {(q.fieldType === 'select' || q.fieldType === 'radio') && (
            <div className="apply-options">
              {q.options?.map((opt) => (
                <button
                  key={opt.value}
                  className={`btn btn--option ${value === opt.label ? 'btn--option-selected' : ''}`}
                  onClick={() => setValue(opt.label)}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          )}

          {q.fieldType === 'checkbox' && (
            <div className="apply-options">
              <button
                className={`btn btn--option ${value === 'Yes' ? 'btn--option-selected' : ''}`}
                onClick={() => setValue('Yes')}
              >
                Yes
              </button>
              <button
                className={`btn btn--option ${value === 'No' ? 'btn--option-selected' : ''}`}
                onClick={() => setValue('No')}
              >
                No
              </button>
            </div>
          )}

          <label className="field-label field-label--checkbox apply-save-toggle">
            <input type="checkbox" checked={save} onChange={(e) => setSave(e.target.checked)} />
            Save this answer for future applications
          </label>

          {busy && (
            <p className="login-hint apply-busy-hint">
              Filling in the form and clicking through any following pages — this can take up to
              a minute.
            </p>
          )}

          <div className="apply-modal__actions">
            <button className="btn btn--ghost" onClick={onCancelApplication} disabled={busy}>
              Cancel application
            </button>
            <button
              className="btn btn--primary"
              disabled={busy || !value}
              onClick={() => onAnswer(q.key, q.label, value, save)}
            >
              {busy ? 'Filling form…' : 'Save & Continue'}
            </button>
          </div>
        </div>
      </div>
    )
  }

  const copy = STATUS_COPY[status.status] || { tone: 'warn', title: status.status, body: null }
  return (
    <div className="apply-overlay">
      <div className={`apply-modal apply-modal--${copy.tone}`}>
        <h3 className="apply-modal__title">{copy.title}</h3>
        <p className="apply-modal__label">{copy.body || status.message}</p>
        <div className="apply-modal__actions">
          <button className="btn btn--primary" onClick={onDismiss}>
            Got it
          </button>
        </div>
      </div>
    </div>
  )
}
