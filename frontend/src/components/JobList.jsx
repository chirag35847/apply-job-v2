import JobCard from './JobCard.jsx'

export default function JobList({ jobs, favorites, onToggleFavorite, onApply, applyBusy }) {
  if (jobs.length === 0) {
    return <div className="empty-state">No jobs yet — log in, then click "Fetch new jobs".</div>
  }

  const favSet = new Set(favorites)

  return (
    <div className="job-list">
      {jobs.map((job) => (
        <JobCard
          key={job.id}
          job={job}
          isFavorite={favSet.has(job.company)}
          onToggleFavorite={onToggleFavorite}
          onApply={onApply}
          applyBusy={applyBusy}
        />
      ))}
    </div>
  )
}
