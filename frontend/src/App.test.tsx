import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App'

const BASE_URL = 'http://localhost:8080'
const API_KEY = 'test-api-key'

const fetchMock = vi.fn<typeof fetch>()

function getUrl(input: Parameters<typeof fetch>[0]): string {
  if (typeof input === 'string') {
    return input
  }
  if (input instanceof URL) {
    return input.toString()
  }
  return input.url
}

function jsonResponse(body: unknown, init: ResponseInit = {}): Response {
  const headers = new Headers(init.headers)
  if (!headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  return new Response(JSON.stringify(body), { ...init, headers })
}

type RouteHandler = () => Response | Promise<Response>

function mockApi(handlers: { health?: RouteHandler; ping?: RouteHandler } = {}) {
  const health = handlers.health ?? (() => jsonResponse({ status: 'ok' }))
  const ping = handlers.ping ?? (() => jsonResponse({ message: 'pong' }))

  fetchMock.mockImplementation(async (input) => {
    const url = getUrl(input)
    if (url === `${BASE_URL}/healthz`) {
      return health()
    }
    if (url === `${BASE_URL}/api/v1/ping`) {
      return ping()
    }
    throw new Error(`Unexpected request in test: ${url}`)
  })
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

beforeEach(() => {
  vi.stubEnv('VITE_API_BASE_URL', BASE_URL)
  vi.stubEnv('VITE_API_KEY', API_KEY)
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
})

describe('foundation page', () => {
  it('renders the product identity, hero, status, wiring and roadmap', async () => {
    mockApi()
    render(<App />)

    expect(screen.getByRole('banner')).toBeInTheDocument()
    expect(screen.getByRole('main')).toBeInTheDocument()
    expect(screen.getByRole('contentinfo')).toBeInTheDocument()

    const headings = screen.getAllByRole('heading', { level: 1 })
    expect(headings).toHaveLength(1)
    expect(headings[0]).toHaveTextContent('The foundation is ready.')
    expect(headings[0]).toHaveTextContent('The calculator is next.')

    expect(within(screen.getByRole('banner')).getByText('Calculator')).toBeInTheDocument()
    expect(within(screen.getByRole('banner')).getByText(/milestone 01/i)).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 2, name: 'System status' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 2, name: "What's wired" })).toBeInTheDocument()
    expect(
      screen.getByRole('heading', { level: 2, name: 'Next: the calculator itself' }),
    ).toBeInTheDocument()

    // The calculator itself is explicitly out of scope for this milestone.
    expect(screen.getByText(/nothing to calculate yet/i)).toBeInTheDocument()
    expect(screen.getByText(/not implemented yet/i)).toBeInTheDocument()
    expect(screen.getByText(/no keypad or evaluator yet/i)).toBeInTheDocument()

    // Only one button exists, and the one link targets a real section.
    expect(screen.getAllByRole('button')).toHaveLength(1)
    expect(screen.getByRole('button', { name: 'Recheck' })).toBeInTheDocument()
    const wiringLink = screen.getByRole('link', { name: /see what's wired/i })
    expect(wiringLink).toHaveAttribute('href', '#whats-wired')
    expect(document.getElementById('whats-wired')).toBeInTheDocument()

    const status = screen.getByRole('status')
    expect(status).toHaveAttribute('aria-live', 'polite')
    expect(within(status).getByRole('heading', { name: 'Backend health' })).toBeInTheDocument()
    expect(within(status).getByRole('heading', { name: 'API key check' })).toBeInTheDocument()

    await screen.findByText('All checks passed')
  })

  it('shows checking states while both requests are in flight', async () => {
    const health = deferred<Response>()
    const ping = deferred<Response>()
    mockApi({ health: () => health.promise, ping: () => ping.promise })
    render(<App />)

    expect(screen.getByRole('status')).toHaveTextContent('Running connection checks…')
    expect(screen.getAllByText('Checking')).toHaveLength(2)

    await act(async () => {
      health.resolve(jsonResponse({ status: 'ok' }))
      ping.resolve(jsonResponse({ message: 'pong' }))
    })

    expect(await screen.findByText('All checks passed')).toBeInTheDocument()
    expect(screen.getByText('Reachable')).toBeInTheDocument()
    expect(screen.getByText('Authenticated')).toBeInTheDocument()
  })

  it('shows both checks passing on a successful health and authenticated ping', async () => {
    mockApi()
    render(<App />)

    expect(await screen.findByText('All checks passed')).toBeInTheDocument()
    expect(
      screen.getByText('The API is reachable and the configured key was accepted.'),
    ).toBeInTheDocument()
    expect(screen.getByText('Reachable')).toBeInTheDocument()
    expect(screen.getByText('Authenticated')).toBeInTheDocument()
    expect(screen.getByText(/GET \/healthz answered 200 OK/i)).toBeInTheDocument()
    expect(screen.getByText(/accepted the key and answered "pong"/i)).toBeInTheDocument()
    expect(screen.getByText('Key configured')).toBeInTheDocument()

    expect(fetchMock).toHaveBeenCalledTimes(2)
    const urls = fetchMock.mock.calls.map(([input]) => getUrl(input))
    expect(urls).toEqual(
      expect.arrayContaining([`${BASE_URL}/healthz`, `${BASE_URL}/api/v1/ping`]),
    )

    const pingCall = fetchMock.mock.calls.find(
      ([input]) => getUrl(input) === `${BASE_URL}/api/v1/ping`,
    )
    const healthCall = fetchMock.mock.calls.find(
      ([input]) => getUrl(input) === `${BASE_URL}/healthz`,
    )
    expect(new Headers(pingCall?.[1]?.headers).get('X-API-Key')).toBe(API_KEY)
    expect(new Headers(healthCall?.[1]?.headers).has('X-API-Key')).toBe(false)
    expect(document.body.textContent).not.toContain(API_KEY)
  })

  it('shows rejected-key feedback when the ping returns 401', async () => {
    mockApi({
      health: () => jsonResponse({ status: 'ok' }),
      ping: () =>
        jsonResponse(
          { error: { code: 'unauthorized', message: 'Missing or invalid API key' } },
          { status: 401, statusText: 'Unauthorized' },
        ),
    })
    render(<App />)

    expect(
      await screen.findByText('The API is reachable, but the key check failed'),
    ).toBeInTheDocument()
    expect(screen.getByText('Reachable')).toBeInTheDocument()
    expect(screen.getByText('Key rejected')).toBeInTheDocument()
    const detail = screen.getByText(/rejected the configured key/i)
    expect(detail).toHaveTextContent(/VITE_API_KEY in frontend\/\.env/i)
    expect(detail).toHaveTextContent(/restart the Vite dev server/i)
    expect(screen.getByText('HTTP 401')).toBeInTheDocument()
    expect(screen.getByText('unauthorized')).toBeInTheDocument()
    expect(document.body.textContent).not.toContain(API_KEY)
  })

  it('shows friendly rate-limit feedback with the Retry-After hint on 429', async () => {
    mockApi({
      health: () => jsonResponse({ status: 'ok' }),
      ping: () =>
        jsonResponse(
          { error: { code: 'rate_limit_exceeded', message: 'Too many requests' } },
          {
            status: 429,
            statusText: 'Too Many Requests',
            headers: { 'Retry-After': '30' },
          },
        ),
    })
    render(<App />)

    expect(
      await screen.findByText('The API is reachable, but the key check failed'),
    ).toBeInTheDocument()
    expect(screen.getByText('Rate limited')).toBeInTheDocument()
    const detail = screen.getByText(/the api is rate limiting requests/i)
    expect(detail).toHaveTextContent(/try again in 30s/i)
    expect(detail).toHaveTextContent(/too many requests/i)
    expect(screen.getByText('HTTP 429')).toBeInTheDocument()
    expect(screen.getByText('rate_limit_exceeded')).toBeInTheDocument()
  })

  it('shows unreachable feedback when the API cannot be reached', async () => {
    mockApi({
      health: () => Promise.reject(new TypeError('Failed to fetch')),
      ping: () => Promise.reject(new TypeError('Failed to fetch')),
    })
    render(<App />)

    expect(await screen.findByText('Both checks failed')).toBeInTheDocument()
    expect(screen.getAllByText('Unreachable')).toHaveLength(2)

    const details = screen.getAllByText(/could not reach the api at http:\/\/localhost:8080/i)
    expect(details).toHaveLength(2)
    expect(details[0]).toHaveTextContent(/make sure the backend is running/i)
  })

  it('shows the backend error message for unexpected failures', async () => {
    mockApi({
      health: () => jsonResponse({ status: 'ok' }),
      ping: () =>
        jsonResponse(
          { error: { code: 'internal_error', message: 'Something broke on the server' } },
          { status: 500, statusText: 'Internal Server Error' },
        ),
    })
    render(<App />)

    expect(
      await screen.findByText('The API is reachable, but the key check failed'),
    ).toBeInTheDocument()
    expect(screen.getByText('Request failed')).toBeInTheDocument()
    expect(screen.getByText(/HTTP 500.*Something broke on the server/i)).toBeInTheDocument()
    expect(screen.getByText('HTTP 500')).toBeInTheDocument()
    expect(screen.getByText('internal_error')).toBeInTheDocument()
  })

  it('refetches on Recheck and updates the state when the API recovers', async () => {
    let pingFails = true
    let pingCalls = 0
    mockApi({
      health: () => jsonResponse({ status: 'ok' }),
      ping: () => {
        pingCalls += 1
        if (pingFails) {
          return jsonResponse(
            { error: { code: 'unauthorized', message: 'Invalid API key' } },
            { status: 401 },
          )
        }
        return jsonResponse({ message: 'pong' })
      },
    })
    render(<App />)

    expect(await screen.findByText('Key rejected')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(2)

    pingFails = false
    fireEvent.click(screen.getByRole('button', { name: 'Recheck' }))

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(4))
    expect(await screen.findByText('All checks passed')).toBeInTheDocument()
    expect(screen.getByText('Authenticated')).toBeInTheDocument()
    expect(screen.queryByText('Key rejected')).not.toBeInTheDocument()
    expect(pingCalls).toBe(2)
  })

  it('guides the user to configure an API key without calling ping', async () => {
    vi.stubEnv('VITE_API_KEY', '')
    let pingCalls = 0
    mockApi({
      health: () => jsonResponse({ status: 'ok' }),
      ping: () => {
        pingCalls += 1
        return jsonResponse({ message: 'pong' })
      },
    })
    render(<App />)

    expect(await screen.findByText(/add an api key/i)).toBeInTheDocument()
    expect(screen.getByText('Reachable')).toBeInTheDocument()
    expect(screen.getByText('Not configured')).toBeInTheDocument()
    expect(screen.getByText('Key missing')).toBeInTheDocument()

    const detail = screen.getByText(/copy frontend\/\.env\.example/i)
    expect(detail).toHaveTextContent(/set VITE_API_KEY/i)
    expect(detail).toHaveTextContent(/restart the Vite dev server/i)

    expect(pingCalls).toBe(0)
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(getUrl(fetchMock.mock.calls[0]![0])).toBe(`${BASE_URL}/healthz`)
  })

  it('aborts in-flight requests on unmount', async () => {
    const health = deferred<Response>()
    const ping = deferred<Response>()
    mockApi({ health: () => health.promise, ping: () => ping.promise })
    const { unmount } = render(<App />)

    const signals = fetchMock.mock.calls.map(([, init]) => init?.signal)
    expect(signals).toHaveLength(2)
    expect(signals.every((signal) => signal instanceof AbortSignal && !signal.aborted)).toBe(true)

    unmount()
    expect(signals.every((signal) => signal instanceof AbortSignal && signal.aborted)).toBe(true)

    // Resolving late must not update unmounted state or trigger another request.
    await act(async () => {
      health.resolve(jsonResponse({ status: 'ok' }))
      ping.resolve(jsonResponse({ message: 'pong' }))
    })
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
})
