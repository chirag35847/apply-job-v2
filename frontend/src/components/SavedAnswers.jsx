import { useState } from 'react'

export default function SavedAnswers({ answers, onAdd, onDelete }) {
  const [expanded, setExpanded] = useState(false)
  const [label, setLabel] = useState('')
  const [value, setValue] = useState('')

  const handleAdd = async (e) => {
    e.preventDefault()
    if (!label.trim() || !value.trim()) return
    await onAdd(label.trim(), 'text', value.trim())
    setLabel('')
    setValue('')
  }

  return (
    <section className="saved-answers">
      <button className="saved-answers__toggle" onClick={() => setExpanded((e) => !e)}>
        <span>{expanded ? '▾' : '▸'}</span> Saved Answers ({answers.length})
      </button>

      {expanded && (
        <div className="saved-answers__body">
          <p className="login-hint">
            Answers used to auto-fill Easy Apply screening questions. Add one here to pre-seed it,
            or they're saved automatically the first time you answer a question during an
            application.
          </p>

          <form className="saved-answers__form" onSubmit={handleAdd}>
            <input
              className="input"
              placeholder="Question (e.g. Years of experience with Go)"
              value={label}
              onChange={(e) => setLabel(e.target.value)}
            />
            <input
              className="input"
              placeholder="Answer"
              value={value}
              onChange={(e) => setValue(e.target.value)}
            />
            <button className="btn btn--primary" type="submit">
              Add
            </button>
          </form>

          {answers.length === 0 ? (
            <p className="empty-state">No saved answers yet.</p>
          ) : (
            <ul className="saved-answers__list">
              {answers.map((a) => (
                <li key={a.id} className="saved-answers__row">
                  <div>
                    <div className="saved-answers__q">{a.questionLabel}</div>
                    <div className="saved-answers__a">{a.answerValue}</div>
                  </div>
                  <button className="link-btn" onClick={() => onDelete(a.id)}>
                    Remove
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </section>
  )
}
