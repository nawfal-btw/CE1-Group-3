// Shows an error from the API. The backend's validation reports every problem at once, one per
// line, after a general first line, e.g.
//   "invalid entry: incident\nunknown incident type 7\nlatitude and longitude must be set together"
// A one-line error is shown as text; a multi-line error as a title plus a list of problems.
export default function ErrorMessage({ message, onDismiss }) {
  if (!message) {
    return null
  }
  const [title, ...problems] = message.split('\n').filter((line) => line.trim() !== '')

  return (
    <div className="notification error" role="alert">
      <div>
        <strong>{title}</strong>
        {problems.length > 0 && (
          <ul className="error-list">
            {problems.map((problem) => (
              <li key={problem}>{problem}</li>
            ))}
          </ul>
        )}
      </div>
      {onDismiss && (
        <button type="button" className="link" onClick={onDismiss}>
          Dismiss
        </button>
      )}
    </div>
  )
}
