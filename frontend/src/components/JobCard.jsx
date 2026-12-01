import { useState } from 'react'

function yoeLabel(job) {
  if (job.yoeMin == null && job.yoeMax == null) return null
  const text =
    job.yoeMax != null && job.yoeMax !== job.yoeMin
      ? `${job.yoeMin}–${job.yoeMax} yrs`
      : `${job.yoeMin}+ yrs`
  return { text, explicit: job.yoeExplicit }
}

export default function JobCard({ job, isFavorite, onToggleFavorite, onApply, applyBusy }) {
  const [expanded, setExpanded] = useState(false)
  const yoe = yoeLabel(job)
  const snippet = job.description?.slice(0, 220) || ''

  return (
    <article className="job-card">
      <div className="job-card__header">
        <div className="job-card__title-block">
          <a className="job-card__title" href={job.jobUrl} target="_blank" rel="noreferrer">
            {job.title}
          </a>
          <div className="job-card__meta">
            <button
              className={`company-chip ${isFavorite ? 'company-chip--fav' : ''}`}
              onClick={() => onToggleFavorite(job.company)}
              title={isFavorite ? 'Remove from favorites' : 'Add to favorite companies'}
            >
              <span className="star">{isFavorite ? '★' : '☆'}</span>
              {job.company}
            </button>
            {job.location && <span className="meta-text">{job.location}</span>}
            {job.postedText && <span className="meta-text">{job.postedText}</span>}
          </div>
        </div>
        <div className="job-card__badges">
          {job.easyApply && (
            <button
              className="badge badge--easy-apply badge--clickable"
              onClick={() => onApply(job)}
              disabled={applyBusy}
            >
              ⚡ Easy Apply
            </button>
          )}
          {yoe && (
            <span className={`badge ${yoe.explicit ? 'badge--explicit' : 'badge--inferred'}`}>
              {yoe.text}
              {!yoe.explicit && <span className="badge__note"> (inferred)</span>}
            </span>
          )}
          {job.seniority && <span className="badge badge--neutral">{job.seniority}</span>}
          {job.employmentType && <span className="badge badge--neutral">{job.employmentType}</span>}
        </div>
      </div>

      {snippet && (
        <p className="job-card__description">
          {expanded ? job.description : snippet + (job.description.length > 220 ? '…' : '')}
          {job.description.length > 220 && (
            <button className="link-btn" onClick={() => setExpanded((e) => !e)}>
              {expanded ? 'Show less' : 'Show more'}
            </button>
          )}
        </p>
      )}
    </article>
  )
}
