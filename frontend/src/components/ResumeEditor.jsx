import { useState, useEffect, useCallback } from 'react'
import { api } from '../api.js'

export default function ResumeEditor() {
  const [content, setContent] = useState('')
  const [saved, setSaved] = useState('')
  const [saving, setSaving] = useState(false)
  const [compiling, setCompiling] = useState(false)
  const [pdfUrl, setPdfUrl] = useState(null)
  const [compileLog, setCompileLog] = useState('')
  const [compileOk, setCompileOk] = useState(null)
  const [error, setError] = useState(null)

  useEffect(() => {
    api
      .getResume()
      .then((r) => {
        setContent(r.content || '')
        setSaved(r.content || '')
      })
      .catch((e) => setError(e.message))
  }, [])

  const dirty = content !== saved

  const handleSave = async () => {
    setSaving(true)
    setError(null)
    try {
      await api.saveResume(content)
      setSaved(content)
    } catch (e) {
      setError(e.message)
    } finally {
      setSaving(false)
    }
  }

  const handleCompile = useCallback(async () => {
    setCompiling(true)
    setError(null)
    try {
      const result = await api.compileResume(content)
      setCompileOk(result.ok)
      setCompileLog(result.log || '')
      if (result.ok && result.pdfBase64) {
        setPdfUrl(`data:application/pdf;base64,${result.pdfBase64}`)
      } else {
        setPdfUrl(null)
      }
    } catch (e) {
      setError(e.message)
    } finally {
      setCompiling(false)
    }
  }, [content])

  return (
    <div className="resume-editor">
      <div className="resume-editor__toolbar">
        <h2>Resume</h2>
        <span className={`resume-editor__dirty ${dirty ? 'resume-editor__dirty--on' : ''}`}>
          {dirty ? 'Unsaved changes' : 'Saved'}
        </span>
        <button className="btn btn--ghost" onClick={handleCompile} disabled={compiling}>
          {compiling ? 'Compiling…' : 'Preview PDF'}
        </button>
        <button className="btn btn--primary" onClick={handleSave} disabled={saving || !dirty}>
          {saving ? 'Saving…' : 'Save'}
        </button>
      </div>

      {error && (
        <div className="error-banner" onClick={() => setError(null)}>
          {error} <span className="error-banner__dismiss">✕</span>
        </div>
      )}

      <div className="resume-editor__body">
        <textarea
          className="resume-editor__textarea"
          value={content}
          onChange={(e) => setContent(e.target.value)}
          spellCheck={false}
        />
        <div className="resume-editor__preview">
          {pdfUrl ? (
            <iframe className="resume-editor__pdf" title="Resume preview" src={pdfUrl} />
          ) : compileOk === false ? (
            <pre className="resume-editor__log">{compileLog}</pre>
          ) : (
            <div className="empty-state">Click "Preview PDF" to compile and see it here.</div>
          )}
        </div>
      </div>
    </div>
  )
}
