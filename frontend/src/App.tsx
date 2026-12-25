import { ApiKeyModal } from './components/ApiKeyModal'
import { Calculator } from './components/Calculator'
import { KeyIcon, MoonIcon, SunIcon } from './components/Icons'
import { useApiKey } from './hooks/useApiKey'
import { useTheme } from './hooks/useTheme'

export default function App() {
  const {
    apiKey,
    isConfigured,
    modal,
    openKeyModal,
    handleKeyRejected,
    handleKeyVerified,
    closeKeyModal,
  } = useApiKey()
  const { theme, toggleTheme } = useTheme()
  const isModalOpen = modal !== null
  const keyActionLabel = isConfigured ? 'Update API key' : 'Set API key'
  const themeLabel = theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'

  return (
    <div className="app-shell">
      <a href="#main" className="skip-link">
        Skip to content
      </a>

      {/* The calculator is inert while the API key dialog is open: it cannot
          be focused or clicked, and the dialog traps Tab. */}
      <main
        id="main"
        inert={isModalOpen}
        className="calculator-panel"
        aria-labelledby="calculator-title"
      >
        <header className="calculator-header">
          <button
            type="button"
            onClick={toggleTheme}
            aria-label={themeLabel}
            title={themeLabel}
            className="icon-control"
          >
            {theme === 'dark' ? <SunIcon /> : <MoonIcon />}
          </button>

          <h1 id="calculator-title" className="calculator-title">
            Calculator
          </h1>

          <button
            type="button"
            onClick={openKeyModal}
            aria-label={keyActionLabel}
            aria-describedby="api-key-status"
            title={`${isConfigured ? 'API key configured' : 'API key required'}. ${keyActionLabel}`}
            className="icon-control"
          >
            <KeyIcon />
            <span
              aria-hidden="true"
              className={`key-status-dot ${isConfigured ? 'is-set' : 'is-missing'}`}
            />
          </button>
          <span id="api-key-status" className="sr-only">
            {isConfigured ? 'API key configured' : 'API key required'}
          </span>
        </header>

        <Calculator apiKey={apiKey} onKeyRejected={handleKeyRejected} />
      </main>

      {modal ? (
        <ApiKeyModal
          // A replaced request (e.g. calculation 401 while Update is open) must
          // remount the dialog so local field/error/verification state resets.
          key={modal.requestId}
          mode={modal.mode}
          initialValue={modal.initialValue}
          initialError={modal.initialError}
          returnFocusTo={modal.returnFocusTo}
          onVerified={handleKeyVerified}
          onCancel={closeKeyModal}
        />
      ) : null}
    </div>
  )
}
