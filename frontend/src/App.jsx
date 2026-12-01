import { useEffect, useState, useCallback } from 'react'
import { api } from './api.js'
import LoginPanel from './components/LoginPanel.jsx'
import FilterBar from './components/FilterBar.jsx'
import JobList from './components/JobList.jsx'
import ApplyModal from './components/ApplyModal.jsx'
import SavedAnswers from './components/SavedAnswers.jsx'

const emptyFilters = {
  keyword: '',
  company: '',
  location: '',
  minYoe: '',
  maxYoe: '',
  favoritesOnly: false,
}

export default function App() {
  const [loggedIn, setLoggedIn] = useState(false)
  const [checkingLogin, setCheckingLogin] = useState(false)
  const [filters, setFilters] = useState(emptyFilters)
  const [jobs, setJobs] = useState([])
  const [favorites, setFavorites] = useState([])
  const [fetching, setFetching] = useState(false)
  const [error, setError] = useState(null)

  const [answers, setAnswers] = useState([])
  const [applyStatus, setApplyStatus] = useState(null)
  const [applyBusy, setApplyBusy] = useState(false)

  const refreshLoginStatus = useCallback(async () => {
    setCheckingLogin(true)
    try {
      const status = await api.loginStatus()
      setLoggedIn(status.loggedIn)
    } catch (e) {
      setError(e.message)
    } finally {
      setCheckingLogin(false)
    }
  }, [])

  const loadFavorites = useCallback(async () => {
    try {
      const favs = await api.listFavorites()
      setFavorites((favs || []).map((f) => f.company))
    } catch (e) {
      setError(e.message)
    }
  }, [])

  const loadJobs = useCallback(async (f) => {
    try {
      const data = await api.listJobs({
        keyword: f.keyword,
        company: f.company,
        location: f.location,
        minYoe: f.minYoe,
        maxYoe: f.maxYoe,
        favoritesOnly: f.favoritesOnly ? 'true' : '',
      })
      setJobs(data || [])
    } catch (e) {
      setError(e.message)
    }
  }, [])

  const loadAnswers = useCallback(async () => {
    try {
      const data = await api.listAnswers()
      setAnswers(data || [])
    } catch (e) {
      setError(e.message)
    }
  }, [])

  useEffect(() => {
    refreshLoginStatus()
    loadFavorites()
    loadAnswers()
  }, [refreshLoginStatus, loadFavorites, loadAnswers])

  // Debounced reload whenever filters change.
  useEffect(() => {
    const t = setTimeout(() => loadJobs(filters), 300)
    return () => clearTimeout(t)
  }, [filters, loadJobs])

  const handleStartLogin = async () => {
    try {
      await api.startLogin()
    } catch (e) {
      setError(e.message)
    }
  }

  const handleFetchJobs = async () => {
    setFetching(true)
    setError(null)
    try {
      await api.fetchJobs()
      await loadJobs(filters)
    } catch (e) {
      setError(e.message)
    } finally {
      setFetching(false)
    }
  }

  const handleToggleFavorite = async (company) => {
    try {
      if (favorites.includes(company)) {
        await api.removeFavorite(company)
        setFavorites((f) => f.filter((c) => c !== company))
      } else {
        await api.addFavorite(company)
        setFavorites((f) => [...f, company])
      }
    } catch (e) {
      setError(e.message)
    }
  }

  const handleApply = async (job) => {
    setApplyBusy(true)
    setError(null)
    try {
      const status = await api.applyStart(job.linkedinJobId)
      setApplyStatus(status)
    } catch (e) {
      setError(e.message)
    } finally {
      setApplyBusy(false)
    }
  }

  const handleAnswer = async (key, label, value, save) => {
    setApplyBusy(true)
    try {
      const status = await api.applyAnswer(key, label, value, save)
      setApplyStatus(status)
      if (save) loadAnswers()
    } catch (e) {
      setError(e.message)
    } finally {
      setApplyBusy(false)
    }
  }

  const handleCancelApplication = async () => {
    setApplyBusy(true)
    try {
      await api.applyCancel()
    } catch (e) {
      setError(e.message)
    } finally {
      setApplyBusy(false)
      setApplyStatus(null)
    }
  }

  const handleAddAnswer = async (label, fieldType, value) => {
    try {
      await api.upsertAnswer(label, fieldType, value)
      await loadAnswers()
    } catch (e) {
      setError(e.message)
    }
  }

  const handleDeleteAnswer = async (id) => {
    try {
      await api.deleteAnswer(id)
      setAnswers((a) => a.filter((x) => x.id !== id))
    } catch (e) {
      setError(e.message)
    }
  }

  return (
    <div className="app">
      <header className="app__header">
        <h1>LinkedIn Job Tracker</h1>
      </header>

      {error && (
        <div className="error-banner" onClick={() => setError(null)}>
          {error} <span className="error-banner__dismiss">✕</span>
        </div>
      )}

      <LoginPanel
        loggedIn={loggedIn}
        checking={checkingLogin}
        onStartLogin={handleStartLogin}
        onRefreshStatus={refreshLoginStatus}
      />

      <SavedAnswers answers={answers} onAdd={handleAddAnswer} onDelete={handleDeleteAnswer} />

      <FilterBar
        filters={filters}
        onChange={setFilters}
        onFetchJobs={handleFetchJobs}
        fetching={fetching}
        jobCount={jobs.length}
      />

      <main>
        <JobList
          jobs={jobs}
          favorites={favorites}
          onToggleFavorite={handleToggleFavorite}
          onApply={handleApply}
          applyBusy={applyBusy}
        />
      </main>

      <ApplyModal
        status={applyStatus}
        busy={applyBusy}
        onAnswer={handleAnswer}
        onDismiss={() => setApplyStatus(null)}
        onCancelApplication={handleCancelApplication}
      />
    </div>
  )
}
