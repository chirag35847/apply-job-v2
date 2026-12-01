export default function FilterBar({ filters, onChange, onFetchJobs, fetching, jobCount }) {
  const set = (key) => (e) => onChange({ ...filters, [key]: e.target.value })

  return (
    <div className="filter-bar">
      <div className="filter-bar__row">
        <input
          className="input"
          placeholder="Keyword (title or description)"
          value={filters.keyword}
          onChange={set('keyword')}
        />
        <input
          className="input"
          placeholder="Company"
          value={filters.company}
          onChange={set('company')}
        />
        <input
          className="input"
          placeholder="Location"
          value={filters.location}
          onChange={set('location')}
        />
      </div>
      <div className="filter-bar__row">
        <label className="field-label">
          Min YOE
          <input
            className="input input--small"
            type="number"
            min="0"
            value={filters.minYoe}
            onChange={set('minYoe')}
          />
        </label>
        <label className="field-label">
          Max YOE
          <input
            className="input input--small"
            type="number"
            min="0"
            value={filters.maxYoe}
            onChange={set('maxYoe')}
          />
        </label>
        <label className="field-label field-label--checkbox">
          <input
            type="checkbox"
            checked={filters.favoritesOnly}
            onChange={(e) => onChange({ ...filters, favoritesOnly: e.target.checked })}
          />
          Favorite companies only
        </label>
        <span className="job-count">{jobCount} job{jobCount === 1 ? '' : 's'}</span>
        <button className="btn btn--primary" onClick={onFetchJobs} disabled={fetching}>
          {fetching ? 'Fetching…' : 'Fetch new jobs'}
        </button>
      </div>
    </div>
  )
}
