import { StrictMode } from 'react'
import { act, createEvent, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App'
import { API_KEY_STORAGE_KEY } from './lib/apiKeyStorage'
import { THEME_STORAGE_KEY } from './hooks/useTheme'

const BASE_URL = 'http://localhost:8080'
const API_KEY = 'test-calculator-key'
const NEW_KEY = 'rotated-test-key'
const CALCULATE_URL = `${BASE_URL}/api/v1/calculate`
const PING_URL = `${BASE_URL}/api/v1/ping`

const KEYPAD_BUTTON_NAMES = [
  '0',
  '1',
  '2',
  '3',
  '4',
  '5',
  '6',
  '7',
  '8',
  '9',
  'Decimal point',
  'Open parenthesis',
  'Close parenthesis',
  'Square root',
  'Percent',
  'Power',
  'Multiply',
  'Divide',
  'Add',
  'Subtract',
  'Backspace',
  'Clear',
  'Calculate',
] as const

/** Backend error responses, in the real backend's status/code/message pairs. */
const ERROR_CASES = [
  {
    expression: '2 + 2',
    status: 400,
    code: 'invalid_expression',
    title: 'Invalid expression',
    message: "Unexpected token ')' at position 6",
    inputInvalid: true,
  },
  {
    expression: '1 / 0',
    status: 400,
    code: 'division_by_zero',
    title: 'Division by zero',
    message: 'Division by zero at position 3',
    inputInvalid: true,
  },
  {
    expression: 'sqrt(-4)',
    status: 400,
    code: 'domain_error',
    title: 'Math domain error',
    message: 'Square root of a negative number at position 1',
    inputInvalid: true,
  },
  {
    expression: '10 ^ 309',
    status: 400,
    code: 'numeric_overflow',
    title: 'Number too large',
    message: 'Numeric overflow at position 4',
    inputInvalid: true,
  },
  {
    expression: '9007199254740992+1',
    status: 400,
    code: 'inexact_result',
    title: 'Inexact result',
    message: 'Exact integer result is not representable in float64 at position 17',
    inputInvalid: true,
  },
  {
    expression: '2 + 2',
    status: 400,
    code: 'invalid_request',
    title: 'Request rejected',
    message: 'The "expression" field is required',
    inputInvalid: false,
  },
  {
    expression: '2 + 2',
    status: 413,
    code: 'payload_too_large',
    title: 'Expression too long',
    message: 'Request body is too large',
    inputInvalid: true,
  },
  {
    expression: '2 + 2',
    status: 415,
    code: 'unsupported_media_type',
    title: 'Unsupported request format',
    message: 'Content-Type must be application/json',
    inputInvalid: false,
  },
] as const

/**
 * Syntactically valid expressions whose failures are semantic. They must pass
 * the local validator and reach the backend, which owns all evaluation errors.
 */
const SEMANTIC_CASES = [
  {
    expression: '1 / 0',
    code: 'division_by_zero',
    title: 'Division by zero',
    message: 'Division by zero at position 3',
  },
  {
    expression: 'sqrt(-4)',
    code: 'domain_error',
    title: 'Math domain error',
    message: 'Square root of a negative number at position 1',
  },
  {
    expression: '10 ^ 309',
    code: 'numeric_overflow',
    title: 'Number too large',
    message: 'Numeric overflow at position 4',
  },
  {
    expression: '0 ^ -1',
    code: 'division_by_zero',
    title: 'Division by zero',
    message: 'Division by zero: zero raised to a negative power at position 3',
  },
  {
    expression: '(-8) ^ (1/3)',
    code: 'domain_error',
    title: 'Math domain error',
    message: 'Negative base requires an integer exponent at position 6',
  },
] as const

/** Local syntax rejections with Go-compatible messages and UTF-16 highlights. */
const VALIDATION_CASES = [
  {
    expression: '2 + * 3',
    message: "Unexpected token '*' at position 5",
    start: 4,
    end: 5,
  },
  {
    expression: '(1 + 2',
    message: "Expected ')' at position 7",
    start: 6,
    end: 6,
  },
  {
    expression: '1.2.3',
    message: 'Invalid number: multiple decimal points at position 4',
    start: 3,
    end: 4,
  },
  {
    expression: 'sin(1)',
    message: "Unknown function or identifier 'sin' at position 1",
    start: 0,
    end: 1,
  },
  {
    expression: '2(3)',
    message: "Unexpected token '(' at position 2",
    start: 1,
    end: 2,
  },
  {
    expression: 'sqrt(9',
    message: "Expected ')' at position 7",
    start: 6,
    end: 6,
  },
  {
    expression: '1e3',
    message: "Unexpected token 'e3' at position 2",
    start: 1,
    end: 2,
  },
  {
    expression: '1 + (',
    message: 'Unexpected end of expression at position 6',
    start: 5,
    end: 5,
  },
  {
    expression: '@',
    message: "Invalid character '@' at position 1",
    start: 0,
    end: 1,
  },
] as const

const fetchMock = vi.fn<typeof fetch>()

function jsonResponse(body: unknown, init: ResponseInit = {}): Response {
  const headers = new Headers(init.headers)
  if (!headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  return new Response(JSON.stringify(body), { ...init, headers })
}

function errorResponse(
  status: number,
  code: string,
  message: string,
  init: ResponseInit = {},
): Response {
  return jsonResponse({ error: { code, message } }, { ...init, status })
}

function getUrl(input: Parameters<typeof fetch>[0]): string {
  if (typeof input === 'string') {
    return input
  }
  if (input instanceof URL) {
    return input.toString()
  }
  return input.url
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function getFetchCall(index = 0): Parameters<typeof fetch> {
  const call = fetchMock.mock.calls[index]
  if (!call) {
    throw new Error(`fetch call ${index} was not made`)
  }
  return call
}

function getRequestInit(index = 0): RequestInit {
  const init = getFetchCall(index)[1]
  if (!init) {
    throw new Error(`fetch call ${index} has no request init`)
  }
  return init
}

function getRequestHeader(name: string, index = 0): string | null {
  return new Headers(getRequestInit(index).headers).get(name)
}

function requestExpression(init: RequestInit | undefined): string {
  const parsed: unknown = JSON.parse(String(init?.body))
  if (!isRecord(parsed) || typeof parsed.expression !== 'string') {
    throw new Error('Request body did not contain an expression string')
  }
  return parsed.expression
}

function deferred<T>() {
  let resolve: (value: T) => void = () => undefined
  let reject: (reason?: unknown) => void = () => undefined
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

type CalculateHandler = (expression: string, init?: RequestInit) => Response | Promise<Response>
type PingHandler = (apiKey: string, init?: RequestInit) => Response | Promise<Response>

interface BackendHandlers {
  calculate?: CalculateHandler
  ping?: PingHandler
}

function mockBackend(handlers: BackendHandlers = {}) {
  const calculateRoute: CalculateHandler =
    handlers.calculate ?? ((expression) => jsonResponse({ expression, result: 16, cached: false }))
  const pingRoute: PingHandler = handlers.ping ?? (() => jsonResponse({ message: 'pong' }))

  fetchMock.mockImplementation(async (input, init) => {
    const url = getUrl(input)
    const headers = new Headers(init?.headers)
    if (url === PING_URL && init?.method === 'GET') {
      return pingRoute(headers.get('X-API-Key') ?? '', init)
    }
    if (url === CALCULATE_URL && init?.method === 'POST') {
      return calculateRoute(requestExpression(init), init)
    }
    throw new Error(`Unexpected request in test: ${init?.method ?? 'GET'} ${url}`)
  })
}

function mockCalculate(handler?: CalculateHandler) {
  mockBackend(handler ? { calculate: handler } : {})
}

function seedStoredKey(key = API_KEY): void {
  sessionStorage.setItem(API_KEY_STORAGE_KEY, key)
}

function clearStoredKey(): void {
  sessionStorage.clear()
  localStorage.clear()
}

function storedKey(): string | null {
  return sessionStorage.getItem(API_KEY_STORAGE_KEY)
}

function lastRequestBody(): { expression: string } {
  return { expression: requestExpression(getRequestInit(fetchMock.mock.calls.length - 1)) }
}

function getExpressionInput(): HTMLTextAreaElement {
  return screen.getByLabelText<HTMLTextAreaElement>('Expression')
}

function typeExpression(value: string): HTMLTextAreaElement {
  const input = getExpressionInput()
  fireEvent.change(input, { target: { value } })
  return input
}

function pressEnter(): void {
  fireEvent.keyDown(getExpressionInput(), { key: 'Enter' })
}

function getKeypad(): HTMLElement {
  return screen.getByRole('group', { name: 'Calculator keypad' })
}

function getCalculateButton(): HTMLElement {
  return within(getKeypad()).getByRole('button', { name: 'Calculate' })
}

function pressKey(name: string | RegExp): void {
  fireEvent.click(within(getKeypad()).getByRole('button', { name }))
}

function getResultRegion(): HTMLElement {
  return screen.getByRole('status')
}

// --- API key dialog helpers -------------------------------------------------

function getDialog(): HTMLElement {
  return screen.getByRole('dialog')
}

function queryDialog(): HTMLElement | null {
  return screen.queryByRole('dialog')
}

function getKeyInput(): HTMLInputElement {
  return within(getDialog()).getByLabelText<HTMLInputElement>('API key')
}

function getSubmitButton(): HTMLElement {
  return within(getDialog()).getByRole('button', { name: /submit/i })
}

function getVerifyingButton(): HTMLElement {
  return within(getDialog()).getByRole('button', { name: /verifying/i })
}

function getRestoreButton(): HTMLElement {
  return within(getDialog()).getByRole('button', { name: 'Restore current key' })
}

function getCancelButton(): HTMLElement {
  return within(getDialog()).getByRole('button', { name: 'Cancel' })
}

function getCloseUpdateButton(): HTMLElement {
  return within(getDialog()).getByRole('button', { name: 'Close update dialog' })
}

function typeApiKey(value: string): HTMLInputElement {
  const input = getKeyInput()
  fireEvent.change(input, { target: { value } })
  return input
}

function submitApiKey(): void {
  fireEvent.click(getSubmitButton())
}

function submitKeyForm(): void {
  const form = getKeyInput().closest('form')
  if (!form) {
    throw new Error('API key form was not found')
  }
  fireEvent.submit(form)
}

function getModalAlert(): HTMLElement {
  return within(getDialog()).getByRole('alert')
}

function getHeaderUpdateButton(): HTMLElement {
  return screen.getByRole('button', { name: 'Update API key' })
}

function getHeaderSetButton(): HTMLElement {
  return screen.getByRole('button', { name: 'Set API key' })
}

/** Waits until the dialog is gone; focus/scroll restoration is asserted separately. */
async function waitForDialogClosed(): Promise<void> {
  await waitFor(() => expect(queryDialog()).not.toBeInTheDocument())
}

/**
 * Waits for the dialog's unmount cleanup to restore focus to the expression
 * field and release the body scroll lock. Body overflow is released in a
 * layout effect; focus is restored in a microtask after the commit removes
 * `inert` (jsdom does not enforce inert, so a real-browser check exercises
 * that ordering). waitFor keeps these assertions robust under load.
 */
async function waitForFocusAndScrollRestored(): Promise<void> {
  await waitFor(() => {
    expect(document.activeElement).toBe(getExpressionInput())
    expect(document.body.style.overflow).not.toBe('hidden')
  })
}

/** Simulates one keystroke at the current selection (jsdom's change event does not). */
function typeIntoInput(input: HTMLInputElement | HTMLTextAreaElement, text: string): void {
  const start = input.selectionStart ?? input.value.length
  const end = input.selectionEnd ?? input.value.length
  const next = input.value.slice(0, start) + text + input.value.slice(end)
  fireEvent.change(input, { target: { value: next } })
}

beforeEach(() => {
  vi.stubEnv('VITE_API_BASE_URL', BASE_URL)
  clearStoredKey()
  seedStoredKey()
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
})

describe('calculator page', () => {
  it('renders a calculator-only page: one h1, main panel, expression field, full keypad, idle result, theme and key controls, and no extra page chrome', () => {
    mockBackend()
    render(<App />)

    const headings = screen.getAllByRole('heading', { level: 1 })
    expect(headings).toHaveLength(1)
    expect(headings[0]).toHaveTextContent('Calculator')

    expect(screen.getByRole('main')).toHaveAccessibleName('Calculator')
    // The page is the calculator: no hero, examples, help, footer, or links
    // beyond the skip link.
    expect(screen.queryByRole('contentinfo')).not.toBeInTheDocument()
    expect(screen.queryByRole('heading', { level: 2 })).not.toBeInTheDocument()
    expect(screen.getAllByRole('link')).toHaveLength(1)
    const bodyText = document.body.textContent ?? ''
    expect(bodyText).not.toMatch(/Try an example|How it works|Session key|Source on GitHub|Use example/i)

    const skipLink = screen.getByRole('link', { name: /skip to content/i })
    expect(skipLink).toHaveAttribute('href', '#main')
    expect(document.getElementById('main')).toBeInTheDocument()

    // Light is the default theme; the toggle is the first header control.
    expect(document.documentElement.dataset.theme).toBe('light')
    const themeToggle = screen.getByRole('button', { name: 'Switch to dark theme' })
    expect(themeToggle).toHaveAttribute('title', 'Switch to dark theme')

    // A stored session key configures the app without opening the dialog or
    // making any request (keys are only stored after verification).
    expect(queryDialog()).toBeNull()
    expect(screen.getByText('API key configured')).toBeInTheDocument()
    expect(screen.queryByText('API key required')).not.toBeInTheDocument()
    expect(getHeaderUpdateButton()).toBeInTheDocument()
    expect(getHeaderUpdateButton()).toHaveAttribute('aria-describedby', 'api-key-status')

    const input = getExpressionInput()
    expect(input).toHaveAttribute('placeholder', 'Type an expression')
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint')
    expect(document.activeElement).toBe(input)
    expect(input.closest('[inert]')).toBeNull()

    const keypad = getKeypad()
    expect(within(keypad).getAllByRole('button')).toHaveLength(KEYPAD_BUTTON_NAMES.length)
    for (const name of KEYPAD_BUTTON_NAMES) {
      expect(within(keypad).getByRole('button', { name })).toBeInTheDocument()
    }

    const region = getResultRegion()
    expect(region).toHaveAttribute('aria-live', 'polite')
    expect(region).toHaveAttribute('aria-busy', 'false')
    expect(region).toHaveAccessibleName('Result')
    expect(within(region).getByText('0')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(bodyText).not.toContain(API_KEY)

    // The key UI is an icon control with a status dot; state is exposed as an
    // accessible description for screen readers.
    expect(getHeaderUpdateButton().querySelector('.key-status-dot')).toHaveClass('is-set')

    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('submits with Enter, sends the exact expression and session key, and shows the API result instead of local math', async () => {
    // The real answer to (5 + 3) * 2 is 16; the mocked API deliberately returns
    // 987.5. Seeing 987.5 proves the displayed result comes from the API and is
    // never computed in the browser.
    mockCalculate((expression) => jsonResponse({ expression, result: 987.5 }))
    render(<App />)

    const input = typeExpression('(5 + 3) * 2')
    pressEnter()

    const region = getResultRegion()
    expect(await within(region).findByText('987.5')).toBeInTheDocument()
    expect(within(region).queryByText('16')).not.toBeInTheDocument()
    expect(screen.queryByText('16')).not.toBeInTheDocument()
    expect(region).toHaveAttribute('aria-busy', 'false')

    expect(input).toHaveValue('(5 + 3) * 2')
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(getUrl(getFetchCall(0)[0])).toBe(CALCULATE_URL)
    const init = getRequestInit(0)
    expect(init.method).toBe('POST')
    const headers = new Headers(init.headers)
    expect(headers.get('Content-Type')).toBe('application/json')
    expect(headers.get('Accept')).toBe('application/json')
    expect(headers.get('X-API-Key')).toBe(API_KEY)
    expect(lastRequestBody()).toEqual({ expression: '(5 + 3) * 2' })
    expect(document.body.textContent).not.toContain(API_KEY)
    expect(queryDialog()).toBeNull()
  })

  it('accepts free typing with decimals, parentheses, and extra whitespace, sending it unchanged', async () => {
    const rawExpression = '  (1.5 + 2.0) * sqrt(4.0)  '
    mockCalculate((expression) => jsonResponse({ expression, result: 3.5 }))
    render(<App />)

    const input = typeExpression(rawExpression)
    pressEnter()

    const region = getResultRegion()
    expect(await within(region).findByText('3.5')).toBeInTheDocument()
    expect(input).toHaveValue(rawExpression)
    expect(lastRequestBody()).toEqual({ expression: rawExpression })
  })

  it('submits with the Calculate (=) button using the session key', async () => {
    mockCalculate((expression) => jsonResponse({ expression, result: 42 }))
    render(<App />)

    typeExpression('6 * 7')
    fireEvent.click(screen.getByRole('button', { name: 'Calculate' }))

    const region = getResultRegion()
    expect(await within(region).findByText('42')).toBeInTheDocument()
    expect(lastRequestBody()).toEqual({ expression: '6 * 7' })
    expect(getRequestHeader('X-API-Key')).toBe(API_KEY)
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('treats the keyboard = key as submit without inserting it and sends the session key', async () => {
    mockCalculate((expression) => jsonResponse({ expression, result: 21 }))
    render(<App />)

    const input = typeExpression('3 * 7')
    const equals = createEvent.keyDown(input, { key: '=' })
    fireEvent(input, equals)
    // The keydown handler must call preventDefault so the browser never inserts
    // '=' into the textarea (jsdom's fireEvent.keyDown alone cannot prove this).
    expect(equals.defaultPrevented).toBe(true)

    const region = getResultRegion()
    expect(await within(region).findByText('21')).toBeInTheDocument()
    expect(input).toHaveValue('3 * 7')
    expect(lastRequestBody()).toEqual({ expression: '3 * 7' })
    expect(getRequestHeader('X-API-Key')).toBe(API_KEY)
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('shows a loading state, blocks duplicate submits, and then displays the result', async () => {
    const pending = deferred<Response>()
    mockCalculate(() => pending.promise)
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    const region = getResultRegion()
    expect(await within(region).findByText(/calculating/i)).toBeInTheDocument()
    expect(region).toHaveAttribute('aria-busy', 'true')
    const calculateButton = screen.getByRole('button', { name: 'Calculate' })
    expect(calculateButton).toBeDisabled()

    pressEnter()
    fireEvent.keyDown(getExpressionInput(), { key: '=' })
    fireEvent.click(calculateButton)
    expect(fetchMock).toHaveBeenCalledTimes(1)

    await act(async () => {
      pending.resolve(jsonResponse({ expression: '2 + 2', result: 4 }))
    })

    expect(await within(region).findByText('4')).toBeInTheDocument()
    expect(region).toHaveAttribute('aria-busy', 'false')
    expect(calculateButton).toBeEnabled()
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('inserts every digit and the decimal point from the keypad without calculating', () => {
    mockBackend()
    render(<App />)

    const input = getExpressionInput()
    for (const digit of ['0', '1', '2', '3', '4', '5', '6', '7', '8', '9']) {
      pressKey('Clear')
      pressKey(digit)
      expect(input).toHaveValue(digit)
    }

    pressKey('Clear')
    pressKey('Decimal point')
    pressKey('5')
    expect(input).toHaveValue('.5')

    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('inserts operators, parentheses, sqrt(, %, and ^ from the keypad as literal tokens', () => {
    mockBackend()
    render(<App />)

    const input = getExpressionInput()
    for (const key of [
      '2',
      'Multiply',
      'Open parenthesis',
      '3',
      'Add',
      '4',
      'Close parenthesis',
      'Divide',
      '5',
      'Subtract',
      '2',
      'Power',
      '3',
      'Percent',
    ]) {
      pressKey(key)
    }
    expect(input).toHaveValue('2*(3+4)/5-2^3%')

    pressKey('Clear')
    for (const key of ['Square root', '2', '5', 'Close parenthesis']) {
      pressKey(key)
    }
    expect(input).toHaveValue('sqrt(25)')

    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('builds nested parentheses from the keypad and sends them verbatim to the API', async () => {
    mockCalculate((expression) => jsonResponse({ expression, result: 20, cached: false }))
    render(<App />)

    for (const key of [
      'Open parenthesis',
      'Open parenthesis',
      '2',
      'Add',
      '3',
      'Close parenthesis',
      'Multiply',
      '4',
      'Close parenthesis',
    ]) {
      pressKey(key)
    }

    const input = getExpressionInput()
    expect(input).toHaveValue('((2+3)*4)')
    expect(input.selectionStart).toBe(9)

    fireEvent.click(within(getKeypad()).getByRole('button', { name: 'Calculate' }))
    const region = getResultRegion()
    expect(await within(region).findByText('20')).toBeInTheDocument()
    expect(lastRequestBody()).toEqual({ expression: '((2+3)*4)' })
    expect(getRequestHeader('X-API-Key')).toBe(API_KEY)
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(queryDialog()).toBeNull()
  })

  it('inserts at the caret, deletes selection-aware with backspace, and clears', () => {
    mockBackend()
    render(<App />)

    const input = typeExpression('2+3')
    input.setSelectionRange(1, 1)
    pressKey('Power')
    expect(input).toHaveValue('2^+3')
    expect(input.selectionStart).toBe(2)

    pressKey('Backspace')
    expect(input).toHaveValue('2+3')
    expect(input.selectionStart).toBe(1)

    input.setSelectionRange(0, 2)
    pressKey('Backspace')
    expect(input).toHaveValue('3')
    expect(input.selectionStart).toBe(0)

    input.setSelectionRange(0, 0)
    pressKey('Backspace')
    expect(input).toHaveValue('3')
    expect(document.activeElement).toBe(input)

    pressKey('Clear')
    expect(input).toHaveValue('')
    expect(input.selectionStart).toBe(0)
    expect(document.activeElement).toBe(input)

    // A token replaces the selected range instead of being inserted beside it.
    typeExpression('12+34')
    input.setSelectionRange(1, 3)
    pressKey('Multiply')
    expect(input).toHaveValue('1*34')
    expect(input.selectionStart).toBe(2)

    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('clears stale results/backend errors on valid edits and shows live local errors on invalid edits', async () => {
    mockBackend({
      calculate: (expression) =>
        expression === '1 / 0'
          ? errorResponse(400, 'division_by_zero', 'Division by zero at position 3')
          : jsonResponse({ expression, result: 4 }),
    })
    render(<App />)

    const region = getResultRegion()
    typeExpression('2 + 2')
    pressEnter()
    expect(await within(region).findByText('4')).toBeInTheDocument()

    typeExpression('3 + 3')
    expect(within(region).queryByText('4')).not.toBeInTheDocument()
    expect(within(region).getByText('0')).toBeInTheDocument()

    typeExpression('1 / 0')
    pressEnter()
    expect(await screen.findByRole('alert')).toBeInTheDocument()

    // Editing to a valid expression clears the backend error and returns to idle.
    typeExpression('2 + 2')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(within(region).getByText('0')).toBeInTheDocument()
    const input = getExpressionInput()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint')
    expect(input.closest('[data-invalid]')).toBeNull()
    expect(getCalculateButton()).toBeEnabled()
    expect(fetchMock).toHaveBeenCalledTimes(2)

    // Editing to a syntactically invalid expression shows the live local error
    // immediately and never calls the API, replacing the previous backend error.
    typeExpression('2 + * 3')
    const liveAlert = await screen.findByRole('alert')
    expect(within(liveAlert).getByText('Invalid expression')).toBeInTheDocument()
    expect(within(liveAlert).getByText("Unexpected token '*' at position 5")).toBeInTheDocument()
    expect(getCalculateButton()).toBeDisabled()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('resets the expression, result, and error with Clear', async () => {
    mockBackend({
      calculate: (expression) =>
        expression === '1 / 0'
          ? errorResponse(400, 'division_by_zero', 'Division by zero at position 3')
          : jsonResponse({ expression, result: 4 }),
    })
    render(<App />)

    const input = getExpressionInput()
    const region = getResultRegion()

    typeExpression('2 + 2')
    pressEnter()
    expect(await within(region).findByText('4')).toBeInTheDocument()

    pressKey('Clear')
    expect(input).toHaveValue('')
    expect(within(region).queryByText('4')).not.toBeInTheDocument()
    expect(within(region).getByText('0')).toBeInTheDocument()

    typeExpression('1 / 0')
    pressEnter()
    expect(await screen.findByRole('alert')).toBeInTheDocument()

    pressKey('Clear')
    expect(input).toHaveValue('')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(within(region).getByText('0')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
})

describe('calculation errors from the backend', () => {
  it.each(ERROR_CASES)(
    'shows "$title" for HTTP $status $code with the backend message verbatim after sending a valid expression',
    async ({ expression, status: httpStatus, code, title, message, inputInvalid }) => {
      mockCalculate(() => errorResponse(httpStatus, code, message))
      render(<App />)

      const input = typeExpression(expression)
      pressEnter()

      const alert = await screen.findByRole('alert')
      expect(within(alert).getByText(title)).toBeInTheDocument()
      expect(within(alert).getByText(message)).toBeInTheDocument()
      // The calculator UI shows a plain annotation, not HTTP/code chips.
      expect(within(alert).queryByText(/HTTP \d/)).not.toBeInTheDocument()
      expect(within(alert).queryByRole('list', { name: 'Error details' })).not.toBeInTheDocument()
      expect(alert).not.toHaveTextContent(code)
      const status = screen.getByRole('status')
      expect(status).toHaveAttribute('aria-busy', 'false')
      // The assertive error alert is a sibling of the polite status region, not nested inside it.
      expect(status).not.toContainElement(alert)
      expect(alert).toHaveAttribute('id', 'calculation-error')
      // Only expression-level failures mark the field invalid; all errors describe it.
      expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
      if (inputInvalid) {
        expect(input).toHaveAttribute('aria-invalid', 'true')
        expect(input.closest('[data-invalid]')).toHaveAttribute('data-invalid', 'true')
      } else {
        expect(input).not.toHaveAttribute('aria-invalid')
        expect(input.closest('[data-invalid]')).toBeNull()
      }
      expect(fetchMock).toHaveBeenCalledTimes(1)
      expect(getRequestHeader('X-API-Key')).toBe(API_KEY)
      expect(requestExpression(getRequestInit())).toBe(expression)
      expect(document.body.textContent).not.toContain(API_KEY)
      expect(queryDialog()).toBeNull()
      expect(storedKey()).toBe(API_KEY)
    },
  )

  it.each(SEMANTIC_CASES)(
    'sends syntactically valid "$expression" to the backend and shows its $code error',
    async ({ expression, code, title, message }) => {
      mockCalculate(() => errorResponse(400, code, message))
      render(<App />)

      const input = typeExpression(expression)
      pressEnter()

      const alert = await screen.findByRole('alert')
      // Backend errors keep title and message; the UI shows no HTTP/code chips.
      expect(within(alert).getByText(title)).toBeInTheDocument()
      expect(within(alert).getByText(message)).toBeInTheDocument()
      expect(within(alert).queryByText(/HTTP \d/)).not.toBeInTheDocument()
      expect(alert).not.toHaveTextContent(code)
      expect(within(alert).queryByText('Invalid expression')).not.toBeInTheDocument()
      expect(fetchMock).toHaveBeenCalledTimes(1)
      expect(getUrl(getFetchCall(0)[0])).toBe(CALCULATE_URL)
      expect(getRequestHeader('X-API-Key')).toBe(API_KEY)
      expect(requestExpression(getRequestInit())).toBe(expression)
      expect(input).toHaveAttribute('aria-invalid', 'true')
      expect(input.closest('[data-invalid]')).toHaveAttribute('data-invalid', 'true')
      expect(queryDialog()).toBeNull()
    },
  )

  it('shows the rate-limit message with a Try again in Ns hint on 429 and keeps the stored key', async () => {
    mockCalculate(() =>
      errorResponse(429, 'rate_limit_exceeded', 'Rate limit exceeded. Try again later.', {
        headers: { 'Retry-After': '30' },
      }),
    )
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Rate limit reached')).toBeInTheDocument()
    expect(within(alert).getByText(/too many requests/i)).toBeInTheDocument()
    expect(within(alert).getByText(/try again in 30s/i)).toBeInTheDocument()
    expect(alert).toHaveTextContent(/per client IP/i)
    const input = getExpressionInput()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input.closest('[data-invalid]')).toBeNull()
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
    expect(queryDialog()).toBeNull()
    expect(storedKey()).toBe(API_KEY)
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('shows an HTTP-date Retry-After hint on 429', async () => {
    const now = Date.parse('2026-01-01T00:00:00Z')
    vi.spyOn(Date, 'now').mockReturnValue(now)
    mockCalculate(() =>
      errorResponse(429, 'rate_limit_exceeded', 'Rate limit exceeded. Try again later.', {
        headers: { 'Retry-After': new Date(now + 45_000).toUTCString() },
      }),
    )
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Rate limit reached')).toBeInTheDocument()
    expect(within(alert).getByText(/try again in 45s/i)).toBeInTheDocument()
  })

  it.each([
    ['without Retry-After', null],
    ['with a malformed Retry-After', 'soon'],
    ['with an unrepresentable huge Retry-After', '1e300'],
  ] as const)(
    'falls back to a wait hint on 429 %s, then recovers on retry',
    async (_label, retryAfter) => {
      let calls = 0
      mockCalculate((expression) => {
        calls += 1
        return calls === 1
          ? errorResponse(
              429,
              'rate_limit_exceeded',
              'Rate limit exceeded. Try again later.',
              retryAfter === null ? {} : { headers: { 'Retry-After': retryAfter } },
            )
          : jsonResponse({ expression, result: 4 })
      })
      render(<App />)

      typeExpression('2 + 2')
      pressEnter()

      const alert = await screen.findByRole('alert')
      expect(within(alert).getByText('Rate limit reached')).toBeInTheDocument()
      expect(within(alert).getByText(/wait a moment, then try again/i)).toBeInTheDocument()
      const input = getExpressionInput()
      expect(input).not.toHaveAttribute('aria-invalid')
      expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')

      // Retrying the same expression replaces the error with the new result.
      pressEnter()
      const region = getResultRegion()
      expect(await within(region).findByText('4')).toBeInTheDocument()
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
      expect(input).not.toHaveAttribute('aria-invalid')
      expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint')
      expect(fetchMock).toHaveBeenCalledTimes(2)
    },
  )

  it('shows a server-error message for 500 responses', async () => {
    mockCalculate(() => errorResponse(500, 'internal_error', 'Internal server error'))
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Server error')).toBeInTheDocument()
    expect(alert).toHaveTextContent(/unexpected error while evaluating/i)
    expect(alert).toHaveTextContent(/server-side problem/i)
    const input = getExpressionInput()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input.closest('[data-invalid]')).toBeNull()
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
  })

  it('shows an unexpected-response error when a 2xx payload is not a calculation result', async () => {
    mockCalculate(() => jsonResponse({ expression: '2 + 2', result: 'four' }))
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Unexpected response')).toBeInTheDocument()
    expect(alert).toHaveTextContent(/not with a calculation result/i)
    const input = getExpressionInput()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('shows unreachable guidance when the network request fails', async () => {
    mockCalculate(() => Promise.reject(new TypeError('Failed to fetch')))
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Cannot reach the API')).toBeInTheDocument()
    expect(within(alert).getByText(`Could not reach the API at ${BASE_URL}.`)).toBeInTheDocument()
    expect(alert).toHaveTextContent(/make sure the go backend is running/i)
    expect(alert).toHaveTextContent(/CORS_ALLOWED_ORIGINS/)
    expect(within(alert).queryByText('HTTP 0')).not.toBeInTheDocument()
    const input = getExpressionInput()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input.closest('[data-invalid]')).toBeNull()
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(queryDialog()).toBeNull()
  })

  it('rejects an empty or whitespace-only submit locally without calling the API', async () => {
    mockBackend()
    render(<App />)

    const input = getExpressionInput()
    fireEvent.click(screen.getByRole('button', { name: 'Calculate' }))
    const firstAlert = await screen.findByRole('alert')
    expect(within(firstAlert).getByText('Enter an expression')).toBeInTheDocument()
    expect(firstAlert).toHaveTextContent(/type a calculation first/i)
    expect(within(firstAlert).queryByText(/HTTP \d/)).not.toBeInTheDocument()
    expect(within(firstAlert).queryByRole('list', { name: 'Error details' })).not.toBeInTheDocument()
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(input.closest('[data-invalid]')).toHaveAttribute('data-invalid', 'true')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
    expect(document.activeElement).toBe(input)
    expect(fetchMock).not.toHaveBeenCalled()
    expect(getCalculateButton()).toBeDisabled()

    // Whitespace is validated live as soon as anything is typed; the friendly
    // empty prompt remains and Enter applies the end-of-field selection.
    typeExpression('   ')
    const liveAlert = await screen.findByRole('alert')
    expect(within(liveAlert).getByText('Enter an expression')).toBeInTheDocument()
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
    expect(input.closest('[data-invalid]')).toHaveAttribute('data-invalid', 'true')
    expect(getCalculateButton()).toBeDisabled()
    expect(fetchMock).not.toHaveBeenCalled()
    pressEnter()
    const secondAlert = await screen.findByRole('alert')
    expect(within(secondAlert).getByText('Enter an expression')).toBeInTheDocument()
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(input.selectionStart).toBe(3)
    expect(input.selectionEnd).toBe(3)
    expect(fetchMock).not.toHaveBeenCalled()
  })
})

describe('frontend syntax validation', () => {
  it.each(VALIDATION_CASES)(
    'rejects "$expression" locally with a Go-compatible message and selects the offending rune',
    async ({ expression, message, start, end }) => {
      mockBackend()
      render(<App />)

      const input = typeExpression(expression)
      pressEnter()

      const alert = await screen.findByRole('alert')
      expect(within(alert).getByText('Invalid expression')).toBeInTheDocument()
      expect(within(alert).getByText(message)).toBeInTheDocument()
      expect(alert).toHaveTextContent(/parentheses, operators, and function calls/i)
      expect(within(alert).queryByText(/HTTP \d/)).not.toBeInTheDocument()
      expect(within(alert).queryByRole('list', { name: 'Error details' })).not.toBeInTheDocument()
      expect(alert).toHaveAttribute('id', 'calculation-error')
      expect(fetchMock).not.toHaveBeenCalled()
      expect(storedKey()).toBe(API_KEY)
      expect(queryDialog()).toBeNull()

      expect(input).toHaveValue(expression)
      expect(input).toHaveAttribute('aria-invalid', 'true')
      expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
      const display = input.closest('[data-invalid]')
      expect(display).not.toBeNull()
      if (display) {
        expect(display).toHaveAttribute('data-invalid', 'true')
      }
      expect(document.activeElement).toBe(input)
      expect(input.selectionStart).toBe(start)
      expect(input.selectionEnd).toBe(end)
    },
  )

  it('rejects an overflowing numeric literal locally as Number too large', async () => {
    const expression = '9'.repeat(309)
    mockBackend()
    render(<App />)

    const input = typeExpression(expression)
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Number too large')).toBeInTheDocument()
    expect(within(alert).getByText('Number is out of range for float64 at position 1')).toBeInTheDocument()
    expect(alert).toHaveTextContent(/64-bit float/i)
    expect(within(alert).queryByText(/HTTP \d/)).not.toBeInTheDocument()
    expect(within(alert).queryByRole('list', { name: 'Error details' })).not.toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(input.selectionStart).toBe(0)
    expect(input.selectionEnd).toBe(1)
    expect(document.activeElement).toBe(input)
  })

  it('reports an overflowing literal after an operator at the literal position', async () => {
    const expression = `1 + ${'9'.repeat(309)}`
    mockBackend()
    render(<App />)

    typeExpression(expression)
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Number too large')).toBeInTheDocument()
    expect(
      within(alert).getByText('Number is out of range for float64 at position 5'),
    ).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
    const input = getExpressionInput()
    expect(input.selectionStart).toBe(4)
    expect(input.selectionEnd).toBe(5)
    expect(input.value.slice(4, 5)).toBe('9')
  })

  it('maps the rune position of an astral-prefixed expression to a UTF-16 selection range', async () => {
    const expression = '𝕏 + @'
    expect(expression.length).toBe(6)
    mockBackend()
    render(<App />)

    const input = typeExpression(expression)
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Invalid expression')).toBeInTheDocument()
    expect(within(alert).getByText("Invalid character '@' at position 5")).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(input)
    expect(input.selectionStart).toBe(5)
    expect(input.selectionEnd).toBe(6)
    expect(input.value.slice(input.selectionStart, input.selectionEnd)).toBe('@')
  })

  it('places the caret at the end for an EOF error after a multibyte space (rune positions, not UTF-16)', async () => {
    const expression = '1 +\u2003'
    expect(expression.length).toBe(4)
    mockBackend()
    render(<App />)

    const input = typeExpression(expression)
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Unexpected end of expression at position 5')).toBeInTheDocument()
    expect(document.activeElement).toBe(input)
    expect(input.selectionStart).toBe(expression.length)
    expect(input.selectionEnd).toBe(expression.length)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('clears a local validation error, highlight, and selection as soon as the expression is edited', async () => {
    mockBackend()
    render(<App />)

    const input = typeExpression('2 + * 3')
    pressEnter()
    expect(await screen.findByRole('alert')).toBeInTheDocument()
    expect(input.selectionStart).toBe(4)
    expect(input.selectionEnd).toBe(5)

    typeExpression('2 + 3')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(within(getResultRegion()).getByText('0')).toBeInTheDocument()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input.closest('[data-invalid]')).toBeNull()
    expect(fetchMock).not.toHaveBeenCalled()
  })
})

describe('live validation as you type', () => {
  it('flags invalid input immediately without submitting, keeps the caret steady, and disables Calculate until fixed', async () => {
    mockBackend()
    render(<App />)

    const input = getExpressionInput()
    const calculate = getCalculateButton()
    const region = getResultRegion()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(calculate).toBeEnabled()

    typeExpression('2 +')
    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Invalid expression')).toBeInTheDocument()
    expect(within(alert).getByText('Unexpected end of expression at position 4')).toBeInTheDocument()
    expect(alert).toHaveTextContent(/parentheses, operators, and function calls/i)
    expect(within(alert).queryByText(/HTTP \d/)).not.toBeInTheDocument()
    expect(within(alert).queryByRole('list', { name: 'Error details' })).not.toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
    expect(input.closest('[data-invalid]')).toHaveAttribute('data-invalid', 'true')
    expect(calculate).toBeDisabled()
    expect(calculate).toHaveAttribute('title', 'Fix the expression to calculate')
    // Live validation never focuses away or selects a range while typing.
    expect(document.activeElement).toBe(input)
    expect(input.selectionStart).toBe(input.selectionEnd)
    expect(within(region).queryByText('16')).not.toBeInTheDocument()

    typeExpression('2 + * 3')
    const updated = await screen.findByRole('alert')
    expect(within(updated).getByText("Unexpected token '*' at position 5")).toBeInTheDocument()
    expect(within(updated).queryByText('Unexpected end of expression at position 4')).not.toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
    expect(calculate).toBeDisabled()
    expect(input.selectionStart).toBe(input.selectionEnd)

    typeExpression('2 + 3')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint')
    expect(input.closest('[data-invalid]')).toBeNull()
    expect(calculate).toBeEnabled()
    expect(calculate).toHaveAttribute('title', 'Calculate (Enter)')
    expect(within(region).getByText('0')).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()

    fireEvent.click(calculate)
    expect(await within(region).findByText('16')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(lastRequestBody()).toEqual({ expression: '2 + 3' })
  })

  it('validates keypad input after every key and enables Calculate once the expression is complete', async () => {
    mockBackend()
    render(<App />)

    const input = getExpressionInput()
    const calculate = getCalculateButton()
    const region = getResultRegion()

    pressKey('2')
    expect(input).toHaveValue('2')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(calculate).toBeEnabled()

    pressKey('Add')
    expect(input).toHaveValue('2+')
    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Invalid expression')).toBeInTheDocument()
    expect(within(alert).getByText('Unexpected end of expression at position 3')).toBeInTheDocument()
    expect(calculate).toBeDisabled()
    expect(fetchMock).not.toHaveBeenCalled()

    // Backspace fixes the incomplete expression live.
    pressKey('Backspace')
    expect(input).toHaveValue('2')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(calculate).toBeEnabled()

    pressKey('Add')
    pressKey('3')
    expect(input).toHaveValue('2+3')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(calculate).toBeEnabled()
    expect(fetchMock).not.toHaveBeenCalled()

    fireEvent.click(calculate)
    expect(await within(region).findByText('16')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(lastRequestBody()).toEqual({ expression: '2+3' })
  })

  it('never submits a live-invalid expression on Enter and selects the offending rune so typing can replace it', async () => {
    mockBackend()
    render(<App />)

    const input = typeExpression('2 + * 3')
    const calculate = getCalculateButton()
    const region = getResultRegion()

    expect(await screen.findByRole('alert')).toBeInTheDocument()
    // Live error: no range selected yet.
    expect(input.selectionStart).toBe(input.selectionEnd)
    expect(calculate).toBeDisabled()

    // Enter attempts validation: no API call, selection moves to the offending '*'.
    pressEnter()
    expect(input.selectionStart).toBe(4)
    expect(input.selectionEnd).toBe(5)
    expect(document.activeElement).toBe(input)
    expect(fetchMock).not.toHaveBeenCalled()
    expect(calculate).toBeDisabled()
    expect(await screen.findByRole('alert')).toBeInTheDocument()

    // Deleting the selected offending rune fixes the expression live.
    pressKey('Backspace')
    expect(input).toHaveValue('2 +  3')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(calculate).toBeEnabled()
    expect(fetchMock).not.toHaveBeenCalled()

    pressEnter()
    expect(await within(region).findByText('16')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(lastRequestBody()).toEqual({ expression: '2 +  3' })
  })

  it('clears a live error when the expression is erased with Backspace or Clear and does not flag an empty field', async () => {
    mockBackend()
    render(<App />)

    const input = getExpressionInput()
    const calculate = getCalculateButton()
    const region = getResultRegion()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(calculate).toBeEnabled()

    pressKey('Open parenthesis')
    expect(input).toHaveValue('(')
    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Unexpected end of expression at position 2')).toBeInTheDocument()
    expect(calculate).toBeDisabled()

    pressKey('Backspace')
    expect(input).toHaveValue('')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input.closest('[data-invalid]')).toBeNull()
    expect(within(region).getByText('0')).toBeInTheDocument()
    expect(calculate).toBeEnabled()
    expect(fetchMock).not.toHaveBeenCalled()

    typeExpression('(')
    expect(await screen.findByRole('alert')).toBeInTheDocument()
    expect(calculate).toBeDisabled()
    pressKey('Clear')
    expect(input).toHaveValue('')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(within(region).getByText('0')).toBeInTheDocument()
    expect(calculate).toBeEnabled()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('keeps the live error and disabled Calculate state across an API key update', async () => {
    mockBackend()
    render(<App />)

    typeExpression('2 +')
    expect(await screen.findByRole('alert')).toBeInTheDocument()
    expect(getCalculateButton()).toBeDisabled()

    fireEvent.click(getHeaderUpdateButton())
    typeApiKey(NEW_KEY)
    submitKeyForm()
    await waitForDialogClosed()

    await waitFor(() => {
      expect(getExpressionInput()).toHaveValue('2 +')
      expect(screen.getByRole('alert')).toHaveTextContent('Invalid expression')
      expect(getCalculateButton()).toBeDisabled()
    })
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(getUrl(getFetchCall(0)[0])).toBe(PING_URL)
  })

  it('leaves Calculate enabled for a backend semantic error so the user can retry', async () => {
    mockBackend({
      calculate: () => errorResponse(400, 'division_by_zero', 'Division by zero at position 3'),
    })
    render(<App />)

    typeExpression('1 / 0')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    const calculate = getCalculateButton()
    expect(calculate).toBeEnabled()

    fireEvent.click(calculate)
    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Division by zero')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    // Backend errors carry a code/status, so they do not disable retry.
    expect(calculate).toBeEnabled()

    pressEnter()
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
  })
})

describe('theme', () => {
  it('toggles between light and dark via the header control and persists only the theme preference', () => {
    mockBackend()
    render(<App />)

    expect(document.documentElement.dataset.theme).toBe('light')
    const toggle = screen.getByRole('button', { name: 'Switch to dark theme' })
    expect(toggle).toHaveAttribute('title', 'Switch to dark theme')

    fireEvent.click(toggle)
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(screen.getByRole('button', { name: 'Switch to light theme' })).toHaveAttribute(
      'title',
      'Switch to light theme',
    )
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark')
    // Only the theme preference is in localStorage; the API key stays session-only.
    expect(localStorage.getItem(API_KEY_STORAGE_KEY)).toBeNull()
    expect(Object.keys(localStorage)).toEqual([THEME_STORAGE_KEY])
    expect(storedKey()).toBe(API_KEY)

    fireEvent.click(screen.getByRole('button', { name: 'Switch to light theme' }))
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('light')
    expect(screen.getByRole('button', { name: 'Switch to dark theme' })).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('defaults to the OS dark preference and lets a stored preference override it', () => {
    vi.stubGlobal(
      'matchMedia',
      vi.fn((query: string) => ({
        matches: query === '(prefers-color-scheme: dark)',
        media: query,
        onchange: null,
        addListener: vi.fn(),
        removeListener: vi.fn(),
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
        dispatchEvent: vi.fn(),
      })),
    )
    mockBackend()
    const first = render(<App />)
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(screen.getByRole('button', { name: 'Switch to light theme' })).toBeInTheDocument()
    first.unmount()

    localStorage.setItem(THEME_STORAGE_KEY, 'light')
    render(<App />)
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(screen.getByRole('button', { name: 'Switch to dark theme' })).toBeInTheDocument()
  })

  it('still toggles in memory when localStorage writes are unavailable', () => {
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('storage blocked')
    })
    mockBackend()
    render(<App />)

    fireEvent.click(screen.getByRole('button', { name: 'Switch to dark theme' }))
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(screen.getByRole('button', { name: 'Switch to light theme' })).toBeInTheDocument()
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBeNull()
  })
})

describe('API key dialog when no key is stored', () => {
  beforeEach(() => {
    clearStoredKey()
  })

  it('opens automatically on mount with no network request, a focused password field, and an enabled Submit button', async () => {
    mockBackend()
    render(<App />)

    const dialog = getDialog()
    expect(dialog).toHaveAccessibleName('Enter your API key')
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(dialog).toHaveAttribute('aria-describedby', 'api-key-modal-description')
    expect(dialog).toHaveTextContent(/GET \/api\/v1\/ping/)
    expect(dialog).toHaveTextContent(/sessionStorage/)
    expect(dialog).toHaveTextContent(/closes only after the API verifies the key/i)
    expect(dialog).toHaveTextContent(/use a demo key/i)
    // The dialog is about the key, not developer setup trivia.
    expect(dialog).not.toHaveTextContent(/CALCULATOR_API_KEY|never built into the app bundle/i)

    const input = getKeyInput()
    expect(input).toHaveAttribute('type', 'password')
    expect(input).toHaveValue('')
    expect(input).toHaveAttribute('aria-describedby', 'api-key-modal-hint')
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(document.activeElement).toBe(input)

    // Empty submission must be possible so it can show a local error; the
    // primary action is visibly and accessibly a Submit button.
    const submit = getSubmitButton()
    expect(submit).toBeEnabled()
    expect(submit).toHaveTextContent('Submit & verify')
    expect(within(dialog).queryByRole('button', { name: /cancel|close|dismiss/i })).not.toBeInTheDocument()
    expect(within(dialog).queryByRole('button', { name: 'Restore current key' })).not.toBeInTheDocument()

    // Background is inert and scroll-locked while the dialog is open.
    expect(getExpressionInput().closest('[inert]')).not.toBeNull()
    expect(document.body.style.overflow).toBe('hidden')
    expect(screen.getByText('API key required')).toBeInTheDocument()
    expect(getHeaderSetButton()).toBeInTheDocument()

    await act(async () => {
      await Promise.resolve()
    })
    expect(fetchMock).not.toHaveBeenCalled()
    expect(storedKey()).toBeNull()
  })

  it('rejects an empty or whitespace-only key locally without any request or storage write', async () => {
    mockBackend()
    render(<App />)

    expect(getSubmitButton()).toBeEnabled()
    fireEvent.click(getSubmitButton())
    const alert = getModalAlert()
    expect(within(alert).getByText('Enter an API key')).toBeInTheDocument()
    expect(within(alert).getByText(/matches CALCULATOR_API_KEY in backend\/\.env/i)).toBeInTheDocument()
    expect(within(alert).getByText(/verified with the API before it is stored/i)).toBeInTheDocument()
    expect(within(alert).queryByText(/HTTP \d/)).not.toBeInTheDocument()
    expect(within(alert).queryByRole('list', { name: 'Error details' })).not.toBeInTheDocument()

    const input = getKeyInput()
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(input).toHaveAttribute('aria-describedby', 'api-key-modal-hint api-key-modal-error')
    expect(fetchMock).not.toHaveBeenCalled()
    expect(storedKey()).toBeNull()
    expect(getDialog()).toBeInTheDocument()

    // Editing clears the local error; whitespace-only is still rejected locally.
    typeApiKey('   ')
    expect(within(getDialog()).queryByRole('alert')).not.toBeInTheDocument()
    expect(input).not.toHaveAttribute('aria-invalid')
    submitApiKey()
    expect(await screen.findByRole('alert')).toHaveTextContent('Enter an API key')
    expect(fetchMock).not.toHaveBeenCalled()
    expect(storedKey()).toBeNull()
  })

  it('toggles password visibility without storing or sending the key', () => {
    mockBackend()
    render(<App />)

    const input = typeApiKey(API_KEY)
    expect(input).toHaveAttribute('type', 'password')

    const show = within(getDialog()).getByRole('button', { name: 'Show API key' })
    expect(show).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(show)

    expect(input).toHaveAttribute('type', 'text')
    expect(input).toHaveValue(API_KEY)
    const hide = within(getDialog()).getByRole('button', { name: 'Hide API key' })
    expect(hide).toHaveAttribute('aria-pressed', 'true')
    expect(document.body.textContent).not.toContain(API_KEY)

    fireEvent.click(hide)
    expect(input).toHaveAttribute('type', 'password')
    expect(input).toHaveValue(API_KEY)
    expect(fetchMock).not.toHaveBeenCalled()
    expect(storedKey()).toBeNull()
  })

  it('traps Tab and Shift+Tab inside the dialog, ignores Escape/backdrop, and only verification can close it', async () => {
    mockBackend()
    render(<App />)

    const input = getKeyInput()
    expect(document.activeElement).toBe(input)
    const toggle = within(getDialog()).getByRole('button', { name: 'Show API key' })
    const submit = getSubmitButton()

    fireEvent.keyDown(input, { key: 'Tab' })
    expect(document.activeElement).toBe(toggle)
    fireEvent.keyDown(toggle, { key: 'Tab' })
    expect(document.activeElement).toBe(submit)
    fireEvent.keyDown(submit, { key: 'Tab' })
    expect(document.activeElement).toBe(input)
    fireEvent.keyDown(input, { key: 'Tab', shiftKey: true })
    expect(document.activeElement).toBe(submit)
    fireEvent.keyDown(submit, { key: 'Tab', shiftKey: true })
    expect(document.activeElement).toBe(toggle)

    fireEvent.keyDown(getDialog(), { key: 'Escape' })
    fireEvent.keyDown(document, { key: 'Escape' })
    const backdrop = getDialog().parentElement
    expect(backdrop).not.toBeNull()
    if (backdrop) {
      fireEvent.mouseDown(backdrop)
      fireEvent.click(backdrop)
    }

    expect(getDialog()).toBeInTheDocument()
    expect(storedKey()).toBeNull()
    expect(fetchMock).not.toHaveBeenCalled()

    // Only a successful verification closes it.
    typeApiKey(API_KEY)
    submitApiKey()
    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()
    expect(storedKey()).toBe(API_KEY)
  })

  it('verifies with GET /api/v1/ping, stores only after 200 {"message":"pong"}, closes, and uses the key for calculations', async () => {
    const pending = deferred<Response>()
    let capturedKey: string | null = null
    let capturedInit: RequestInit | undefined
    mockBackend({
      ping: (key, init) => {
        capturedKey = key
        capturedInit = init
        return pending.promise
      },
    })
    render(<App />)

    const input = typeApiKey(`  ${API_KEY}  `)
    submitApiKey()

    // Verifying state: disabled submit, read-only input, busy dialog, no double submit.
    expect(getVerifyingButton()).toBeDisabled()
    expect(getVerifyingButton()).toHaveTextContent('Verifying…')
    expect(getDialog()).toHaveAttribute('aria-busy', 'true')
    expect(input).toHaveAttribute('readonly')
    expect(within(getDialog()).getByRole('button', { name: /show api key|hide api key/i })).toBeDisabled()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(storedKey()).toBeNull()

    fireEvent.submit(getKeyInput().closest('form') ?? document.body)
    fireEvent.click(getVerifyingButton())
    expect(fetchMock).toHaveBeenCalledTimes(1)

    await act(async () => {
      pending.resolve(jsonResponse({ message: 'pong' }))
    })

    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()
    expect(capturedKey).toBe(API_KEY)
    expect(capturedInit?.method).toBe('GET')
    expect(getUrl(getFetchCall(0)[0])).toBe(PING_URL)
    expect(getRequestHeader('X-API-Key')).toBe(API_KEY)
    expect(getRequestHeader('Accept')).toBe('application/json')
    expect(getRequestInit(0).body).toBeUndefined()
    expect(storedKey()).toBe(API_KEY)
    expect(screen.getByText('API key configured')).toBeInTheDocument()
    expect(getHeaderUpdateButton()).toBeInTheDocument()
    expect(getExpressionInput().closest('[inert]')).toBeNull()
    // Focus returns from the initial dialog to the expression field.
    expect(document.activeElement).toBe(getExpressionInput())
    expect(document.body.textContent).not.toContain(API_KEY)
    expect(fetchMock).toHaveBeenCalledTimes(1)

    // The verified key powers the next calculation.
    typeExpression('2 + 2')
    pressEnter()
    const region = getResultRegion()
    expect(await within(region).findByText('16')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(getUrl(getFetchCall(1)[0])).toBe(CALCULATE_URL)
    expect(getRequestHeader('X-API-Key', 1)).toBe(API_KEY)
    expect(lastRequestBody()).toEqual({ expression: '2 + 2' })
    expect(document.body.textContent).not.toContain(API_KEY)
  })

  it('rejects a 401, keeps the dialog open, marks the key invalid, and does not store or auto-retry', async () => {
    mockBackend({
      ping: () => errorResponse(401, 'unauthorized', 'Missing or invalid API key'),
    })
    render(<App />)

    typeApiKey('wrong-key')
    submitApiKey()

    const alert = await within(getDialog()).findByRole('alert')
    expect(within(alert).getByText('API key rejected')).toBeInTheDocument()
    expect(within(alert).getByText('The API rejected that key.')).toBeInTheDocument()
    expect(alert).toHaveTextContent(/CALCULATOR_API_KEY/)
    expect(alert).toHaveTextContent(/then try again/i)
    expect(alert).not.toHaveTextContent(/Update API key/)
    expect(alert).not.toHaveTextContent(/VITE_/)
    expect(within(alert).queryByText(/HTTP \d/)).not.toBeInTheDocument()
    expect(alert).not.toHaveTextContent('unauthorized')

    const input = getKeyInput()
    expect(input).toHaveValue('wrong-key')
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(input).toHaveAttribute('aria-describedby', 'api-key-modal-hint api-key-modal-error')
    expect(document.activeElement).toBe(input)
    expect(getSubmitButton()).toBeEnabled()
    expect(storedKey()).toBeNull()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(queryDialog()).toBeInTheDocument()

    await act(async () => {
      await Promise.resolve()
    })
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('shows rate-limit guidance on 429 (not a bad-key message) and does not store or auto-retry', async () => {
    mockBackend({
      ping: () =>
        errorResponse(429, 'rate_limit_exceeded', 'Rate limit exceeded. Try again later.', {
          headers: { 'Retry-After': '30' },
        }),
    })
    render(<App />)

    typeApiKey(API_KEY)
    submitApiKey()

    const alert = await within(getDialog()).findByRole('alert')
    expect(within(alert).getByText('Rate limit reached')).toBeInTheDocument()
    expect(within(alert).getByText('Too many requests. Try again in 30s.')).toBeInTheDocument()
    expect(alert).toHaveTextContent(/per client IP/i)
    expect(alert).not.toHaveTextContent(/rejected/i)
    expect(getKeyInput()).not.toHaveAttribute('aria-invalid')
    expect(getSubmitButton()).toBeEnabled()
    expect(storedKey()).toBeNull()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(getDialog()).toBeInTheDocument()

    await act(async () => {
      await Promise.resolve()
    })
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it.each([
    {
      name: 'network failure',
      title: 'Cannot reach the API',
      text: /could not reach the api/i,
      ping: () => Promise.reject(new TypeError('Failed to fetch')),
    },
    {
      name: '500 server error',
      title: 'Server error',
      text: /while verifying the key/i,
      ping: () => errorResponse(500, 'internal_error', 'Internal server error'),
    },
  ] as const)(
    'keeps the dialog open on $name, shows $title, and stores nothing',
    async ({ title, text, ping }) => {
      mockBackend({ ping })
      render(<App />)

      typeApiKey(API_KEY)
      submitApiKey()

      const alert = await within(getDialog()).findByRole('alert')
      expect(within(alert).getByText(title)).toBeInTheDocument()
      expect(alert).toHaveTextContent(text)
      expect(getKeyInput()).not.toHaveAttribute('aria-invalid')
      expect(storedKey()).toBeNull()
      expect(fetchMock.mock.calls.length).toBe(1)
      expect(queryDialog()).toBeInTheDocument()
    },
  )

  it.each([
    ['200 HTML page from a proxy', new Response('<html><body>OK</body></html>', { status: 200, headers: { 'Content-Type': 'text/html' } })],
    ['200 JSON without a message', jsonResponse({})],
    ['200 JSON with a different message', jsonResponse({ message: 'nope' })],
  ] as const)(
    'treats %s as an invalid verification response, keeps the dialog open, and stores nothing',
    async (_label, response) => {
      mockBackend({ ping: () => response })
      render(<App />)

      typeApiKey(API_KEY)
      submitApiKey()

      const alert = await within(getDialog()).findByRole('alert')
      expect(within(alert).getByText('Unexpected response')).toBeInTheDocument()
      expect(within(alert).getByText(/not with a key verification response/i)).toBeInTheDocument()
      expect(within(alert).queryByText(/HTTP \d/)).not.toBeInTheDocument()
      expect(alert).not.toHaveTextContent('invalid_response')
      expect(alert).toHaveTextContent(/VITE_API_BASE_URL/)
      expect(getKeyInput()).not.toHaveAttribute('aria-invalid')
      expect(storedKey()).toBeNull()
      expect(fetchMock).toHaveBeenCalledTimes(1)
      expect(queryDialog()).toBeInTheDocument()
    },
  )

  it('succeeds only for the exact {"message":"pong"} payload', async () => {
    mockBackend({ ping: () => jsonResponse({ message: 'pong' }) })
    render(<App />)

    typeApiKey(API_KEY)
    submitApiKey()

    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()
    expect(storedKey()).toBe(API_KEY)
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('treats a blank stored value as absent and clears an unusable stored key after a calculation 401', async () => {
    sessionStorage.setItem(API_KEY_STORAGE_KEY, '   \t ')
    mockBackend()
    const { unmount } = render(<App />)
    expect(getDialog()).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
    unmount()

    clearStoredKey()
    sessionStorage.setItem(API_KEY_STORAGE_KEY, 'corrupt-session-value')
    mockBackend({ calculate: () => errorResponse(401, 'unauthorized', 'Missing or invalid API key') })
    render(<App />)

    expect(queryDialog()).toBeNull()
    expect(screen.getByText('API key configured')).toBeInTheDocument()
    typeExpression('2 + 2')
    pressEnter()

    const dialog = await screen.findByRole('dialog')
    const alert = within(dialog).getByRole('alert')
    expect(within(alert).getByText('API key rejected')).toBeInTheDocument()
    expect(storedKey()).toBeNull()
    expect(getKeyInput()).toHaveValue('')
    expect(getExpressionInput()).toHaveValue('2 + 2')
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('still works in memory when sessionStorage is unavailable', async () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('storage blocked')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('storage blocked')
    })
    mockBackend()
    render(<App />)

    expect(getDialog()).toBeInTheDocument()
    typeApiKey(API_KEY)
    submitApiKey()
    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()

    expect(screen.getByText('API key configured')).toBeInTheDocument()
    typeExpression('2 + 2')
    pressEnter()
    expect(await within(getResultRegion()).findByText('16')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('remains stable under StrictMode: one dialog, one verification request, one stored key', async () => {
    mockBackend()
    render(
      <StrictMode>
        <App />
      </StrictMode>,
    )

    expect(screen.getAllByRole('dialog')).toHaveLength(1)
    const input = getKeyInput()
    expect(document.activeElement).toBe(input)
    expect(fetchMock).not.toHaveBeenCalled()

    typeApiKey(API_KEY)
    submitApiKey()

    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(storedKey()).toBe(API_KEY)
    expect(screen.getByText('API key configured')).toBeInTheDocument()
  })
})

describe('API key dialog when a key is already stored', () => {
  it('does not open on load and makes no verification request; a new empty session asks again', () => {
    mockBackend()
    const { unmount } = render(<App />)

    expect(queryDialog()).toBeNull()
    expect(screen.getByText('API key configured')).toBeInTheDocument()
    expect(getHeaderUpdateButton()).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
    expect(storedKey()).toBe(API_KEY)

    unmount()
    clearStoredKey()
    mockBackend()
    render(<App />)

    expect(getDialog()).toBeInTheDocument()
    expect(screen.getByText('API key required')).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('opens "Update API key" prefilled with the current key, traps focus, and verifies it unchanged', async () => {
    let pingKey: string | null = null
    mockBackend({
      ping: (key) => {
        pingKey = key
        return jsonResponse({ message: 'pong' })
      },
    })
    render(<App />)

    fireEvent.click(getHeaderUpdateButton())

    const dialog = getDialog()
    expect(dialog).toHaveAccessibleName('Update API key')
    expect(dialog).toHaveTextContent(/submit the current key to keep it/i)
    const input = getKeyInput()
    expect(input).toHaveAttribute('type', 'password')
    expect(input).toHaveValue(API_KEY)
    expect(document.activeElement).toBe(input)
    expect(input.selectionStart).toBe(0)
    expect(input.selectionEnd).toBe(API_KEY.length)
    expect(getRestoreButton()).toBeInTheDocument()
    const cancel = getCancelButton()
    const close = getCloseUpdateButton()
    expect(cancel).toBeEnabled()
    expect(close).toBeEnabled()
    expect(dialog).toHaveTextContent(/Changes are saved only after the API verifies the key. Cancel keeps the current key/i)
    expect(getExpressionInput().closest('[inert]')).not.toBeNull()
    expect(document.body.style.overflow).toBe('hidden')

    // Update mode traps Tab across Close, input, reveal, Submit, Restore, and Cancel.
    const toggle = within(dialog).getByRole('button', { name: 'Show API key' })
    const submit = getSubmitButton()
    const restore = getRestoreButton()
    fireEvent.keyDown(input, { key: 'Tab', shiftKey: true })
    expect(document.activeElement).toBe(close)
    fireEvent.keyDown(close, { key: 'Tab' })
    expect(document.activeElement).toBe(input)
    fireEvent.keyDown(input, { key: 'Tab' })
    expect(document.activeElement).toBe(toggle)
    fireEvent.keyDown(toggle, { key: 'Tab' })
    expect(document.activeElement).toBe(submit)
    fireEvent.keyDown(submit, { key: 'Tab' })
    expect(document.activeElement).toBe(restore)
    fireEvent.keyDown(restore, { key: 'Tab' })
    expect(document.activeElement).toBe(cancel)
    fireEvent.keyDown(cancel, { key: 'Tab' })
    expect(document.activeElement).toBe(close)

    // Submitting the prefilled key unchanged verifies it and closes.
    submitKeyForm()
    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()

    expect(pingKey).toBe(API_KEY)
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(getUrl(getFetchCall(0)[0])).toBe(PING_URL)
    expect(getRequestHeader('X-API-Key')).toBe(API_KEY)
    expect(storedKey()).toBe(API_KEY)
    expect(screen.getByText('API key configured')).toBeInTheDocument()
    expect(getExpressionInput().closest('[inert]')).toBeNull()
  })

  it('returns focus to the Update API key trigger after closing the update dialog', async () => {
    mockBackend()
    render(<App />)

    const trigger = getHeaderUpdateButton()
    trigger.focus()
    expect(document.activeElement).toBe(trigger)
    fireEvent.click(trigger)

    expect(getDialog()).toHaveAccessibleName('Update API key')
    expect(getKeyInput()).toHaveValue(API_KEY)
    submitKeyForm()
    await waitForDialogClosed()
    await waitFor(() => {
      expect(document.activeElement).toBe(trigger)
      expect(document.body.style.overflow).not.toBe('hidden')
      expect(getExpressionInput().closest('[inert]')).toBeNull()
    })
  })

  it('cancels the update dialog with Cancel, keeps the stored key and expression, and returns focus to the trigger', async () => {
    mockBackend()
    render(<App />)

    typeExpression('2 + 2')
    const trigger = getHeaderUpdateButton()
    trigger.focus()
    fireEvent.click(trigger)

    expect(getDialog()).toHaveAccessibleName('Update API key')
    typeApiKey('replacement-key')
    fireEvent.click(getCancelButton())

    await waitForDialogClosed()
    await waitFor(() => {
      expect(document.activeElement).toBe(trigger)
      expect(document.body.style.overflow).not.toBe('hidden')
      expect(getExpressionInput().closest('[inert]')).toBeNull()
    })
    expect(storedKey()).toBe(API_KEY)
    expect(screen.getByText('API key configured')).toBeInTheDocument()
    expect(getExpressionInput()).toHaveValue('2 + 2')
    expect(fetchMock).not.toHaveBeenCalled()

    // The original key remains in use for the next calculation.
    pressEnter()
    expect(await within(getResultRegion()).findByText('16')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(getRequestHeader('X-API-Key')).toBe(API_KEY)
    expect(lastRequestBody()).toEqual({ expression: '2 + 2' })
  })

  it('dismisses the update dialog with Escape, the close icon, and a backdrop click without changing the stored key', async () => {
    mockBackend()
    render(<App />)
    const trigger = getHeaderUpdateButton()

    const openUpdate = () => {
      trigger.focus()
      fireEvent.click(trigger)
      expect(getDialog()).toHaveAccessibleName('Update API key')
    }
    const expectCancelled = async () => {
      await waitForDialogClosed()
      await waitFor(() => {
        expect(document.activeElement).toBe(trigger)
        expect(document.body.style.overflow).not.toBe('hidden')
        expect(getExpressionInput().closest('[inert]')).toBeNull()
      })
      expect(storedKey()).toBe(API_KEY)
      expect(screen.getByText('API key configured')).toBeInTheDocument()
      expect(fetchMock).not.toHaveBeenCalled()
    }

    // Escape closes the update dialog even after editing the field.
    openUpdate()
    typeApiKey('replacement-key')
    fireEvent.keyDown(getDialog(), { key: 'Escape' })
    await expectCancelled()

    // The header close icon closes it.
    openUpdate()
    typeApiKey('another-key')
    fireEvent.click(getCloseUpdateButton())
    await expectCancelled()

    // Clicks inside the dialog do not close it; a backdrop click does.
    openUpdate()
    fireEvent.click(getDialog())
    expect(getDialog()).toBeInTheDocument()
    const backdrop = getDialog().parentElement
    expect(backdrop).not.toBeNull()
    if (backdrop) {
      fireEvent.click(backdrop)
    }
    await expectCancelled()
  })

  it('cancels an in-flight update verification, aborts the ping, and keeps the stored key', async () => {
    const pending = deferred<Response>()
    let capturedSignal: AbortSignal | undefined
    mockBackend({
      ping: (_key, init) => {
        capturedSignal = init?.signal ?? undefined
        return pending.promise
      },
    })
    render(<App />)

    const trigger = getHeaderUpdateButton()
    trigger.focus()
    fireEvent.click(trigger)
    typeApiKey(NEW_KEY)
    submitApiKey()

    expect(getVerifyingButton()).toBeDisabled()
    expect(getDialog()).toHaveAttribute('aria-busy', 'true')
    expect(getCancelButton()).toBeEnabled()
    expect(getCloseUpdateButton()).toBeEnabled()
    expect(fetchMock).toHaveBeenCalledTimes(1)

    fireEvent.click(getCancelButton())
    await waitForDialogClosed()
    await waitFor(() => {
      expect(document.activeElement).toBe(trigger)
      expect(document.body.style.overflow).not.toBe('hidden')
      expect(getExpressionInput().closest('[inert]')).toBeNull()
    })
    expect(capturedSignal).toBeInstanceOf(AbortSignal)
    expect(capturedSignal?.aborted).toBe(true)
    expect(storedKey()).toBe(API_KEY)

    // A late verification response after cancellation must not store the key,
    // reopen anything, or change the active key.
    await act(async () => {
      pending.resolve(jsonResponse({ message: 'pong' }))
      await Promise.resolve()
      await Promise.resolve()
    })
    expect(queryDialog()).toBeNull()
    expect(storedKey()).toBe(API_KEY)
    expect(screen.getByText('API key configured')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(1)

    typeExpression('2 + 2')
    pressEnter()
    expect(await within(getResultRegion()).findByText('16')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(getRequestHeader('X-API-Key', 1)).toBe(API_KEY)
  })

  it('replaces the key after a successful update, clears stale calculation state, preserves the expression, and uses the new key next', async () => {
    mockBackend({
      calculate: (expression, init) => {
        const key = new Headers(init?.headers).get('X-API-Key')
        return jsonResponse({ expression, result: key === NEW_KEY ? 99 : 16 })
      },
      ping: (key) => (key === NEW_KEY ? jsonResponse({ message: 'pong' }) : errorResponse(401, 'unauthorized', 'Missing or invalid API key')),
    })
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()
    const region = getResultRegion()
    expect(await within(region).findByText('16')).toBeInTheDocument()
    expect(getRequestHeader('X-API-Key', 0)).toBe(API_KEY)

    fireEvent.click(getHeaderUpdateButton())
    expect(getKeyInput()).toHaveValue(API_KEY)
    typeApiKey(NEW_KEY)
    submitApiKey()

    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()
    expect(storedKey()).toBe(NEW_KEY)
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(getUrl(getFetchCall(1)[0])).toBe(PING_URL)
    expect(getRequestHeader('X-API-Key', 1)).toBe(NEW_KEY)

    // A key change clears the old result/error but keeps the expression text.
    expect(within(region).queryByText('16')).not.toBeInTheDocument()
    expect(within(region).getByText('0')).toBeInTheDocument()
    expect(getExpressionInput()).toHaveValue('2 + 2')
    expect(getExpressionInput().closest('[data-invalid]')).toBeNull()

    pressEnter()
    expect(await within(region).findByText('99')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(getUrl(getFetchCall(2)[0])).toBe(CALCULATE_URL)
    expect(getRequestHeader('X-API-Key', 2)).toBe(NEW_KEY)
    expect(requestExpression(getRequestInit(2))).toBe('2 + 2')
  })

  it('keeps the old key when an update fails, restores the current key, verifies it, and reloads cleanly', async () => {
    mockBackend({
      ping: (key) =>
        key === API_KEY
          ? jsonResponse({ message: 'pong' })
          : errorResponse(401, 'unauthorized', 'Missing or invalid API key'),
    })
    const { unmount } = render(<App />)

    fireEvent.click(getHeaderUpdateButton())
    const input = typeApiKey('wrong-replacement-key')
    expect(input).toHaveValue('wrong-replacement-key')
    submitApiKey()

    const alert = await within(getDialog()).findByRole('alert')
    expect(within(alert).getByText('API key rejected')).toBeInTheDocument()
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(storedKey()).toBe(API_KEY)
    expect(getRestoreButton()).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(document.body.style.overflow).toBe('hidden')

    // Restore refills the verified stored key and clears the error without closing or requesting.
    fireEvent.click(getRestoreButton())
    expect(input).toHaveValue(API_KEY)
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(within(getDialog()).queryByRole('alert')).not.toBeInTheDocument()
    expect(getDialog()).toBeInTheDocument()
    expect(document.activeElement).toBe(input)
    expect(input.selectionStart).toBe(0)
    expect(input.selectionEnd).toBe(API_KEY.length)
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(storedKey()).toBe(API_KEY)

    // The user still must submit and pass verification to close.
    submitApiKey()
    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(getUrl(getFetchCall(1)[0])).toBe(PING_URL)
    expect(getRequestHeader('X-API-Key', 1)).toBe(API_KEY)
    expect(storedKey()).toBe(API_KEY)

    // Reloading in the same tab/session recovers the stored key with no dialog and no ping.
    unmount()
    fetchMock.mockClear()
    render(<App />)
    expect(queryDialog()).toBeNull()
    expect(screen.getByText('API key configured')).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
    expect(storedKey()).toBe(API_KEY)

    typeExpression('2 + 2')
    pressEnter()
    expect(await within(getResultRegion()).findByText('16')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(getRequestHeader('X-API-Key')).toBe(API_KEY)
  })

  it('appends later typing when Restore is clicked while the field already holds the current key', () => {
    mockBackend()
    render(<App />)

    fireEvent.click(getHeaderUpdateButton())
    const input = getKeyInput()
    expect(input).toHaveValue(API_KEY)

    // Restore with no value change: clears error/selects directly, without
    // leaving a pending select-all for the next value change.
    fireEvent.click(getRestoreButton())
    expect(getDialog()).toBeInTheDocument()
    expect(within(getDialog()).queryByRole('alert')).not.toBeInTheDocument()
    expect(document.activeElement).toBe(input)
    expect(input.selectionStart).toBe(0)
    expect(input.selectionEnd).toBe(API_KEY.length)

    // Move the caret to the end and type X, Y: both must append.
    input.setSelectionRange(API_KEY.length, API_KEY.length)
    typeIntoInput(input, 'X')
    expect(input.value).toBe(`${API_KEY}X`)
    // Buggy pending select-all would have selected the whole field after X.
    expect(input.selectionStart).toBe(input.value.length)
    expect(input.selectionEnd).toBe(input.value.length)

    typeIntoInput(input, 'Y')
    expect(input.value).toBe(`${API_KEY}XY`)
    expect(getDialog()).toBeInTheDocument()
    expect(storedKey()).toBe(API_KEY)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('appends later typing after Restore following a failed unchanged submit', async () => {
    mockBackend({
      ping: () => errorResponse(401, 'unauthorized', 'Missing or invalid API key'),
    })
    render(<App />)

    fireEvent.click(getHeaderUpdateButton())
    const input = getKeyInput()
    submitApiKey() // unchanged key → 401
    const alert = await within(getDialog()).findByRole('alert')
    expect(within(alert).getByText('API key rejected')).toBeInTheDocument()
    expect(input).toHaveValue(API_KEY)
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(fetchMock).toHaveBeenCalledTimes(1)

    fireEvent.click(getRestoreButton())
    expect(within(getDialog()).queryByRole('alert')).not.toBeInTheDocument()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input).toHaveValue(API_KEY)
    expect(document.activeElement).toBe(input)
    expect(input.selectionStart).toBe(0)
    expect(input.selectionEnd).toBe(API_KEY.length)

    input.setSelectionRange(API_KEY.length, API_KEY.length)
    typeIntoInput(input, 'X')
    expect(input.value).toBe(`${API_KEY}X`)
    expect(input.selectionStart).toBe(input.value.length)
    expect(input.selectionEnd).toBe(input.value.length)

    typeIntoInput(input, 'Y')
    expect(input.value).toBe(`${API_KEY}XY`)
    expect(getDialog()).toBeInTheDocument()
    expect(storedKey()).toBe(API_KEY)
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('still selects the restored key after restoring a different value, without leaving a pending select-all', async () => {
    mockBackend({
      ping: (key) =>
        key === API_KEY
          ? jsonResponse({ message: 'pong' })
          : errorResponse(401, 'unauthorized', 'Missing or invalid API key'),
    })
    render(<App />)

    fireEvent.click(getHeaderUpdateButton())
    const input = typeApiKey('wrong-replacement-key')
    submitApiKey()
    await within(getDialog()).findByRole('alert')

    fireEvent.click(getRestoreButton())
    expect(input).toHaveValue(API_KEY)
    expect(within(getDialog()).queryByRole('alert')).not.toBeInTheDocument()
    expect(document.activeElement).toBe(input)
    expect(input.selectionStart).toBe(0)
    expect(input.selectionEnd).toBe(API_KEY.length)

    // The refilled key is selected, so the next keystroke replaces it...
    typeIntoInput(input, 'Z')
    expect(input.value).toBe('Z')
    expect(input.selectionStart).toBe(input.value.length)
    expect(input.selectionEnd).toBe(input.value.length)

    // ...and the pending flag is cleared, so the following keystroke appends.
    typeIntoInput(input, 'W')
    expect(input.value).toBe('ZW')
    expect(getDialog()).toBeInTheDocument()
    expect(storedKey()).toBe(API_KEY)
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it.each([
    {
      name: '401 rejected',
      title: 'API key rejected',
      text: /rejected that key/i,
      inputInvalid: true,
      ping: () => errorResponse(401, 'unauthorized', 'Missing or invalid API key'),
    },
    {
      name: '429 rate limited',
      title: 'Rate limit reached',
      text: /try again in 20s/i,
      inputInvalid: false,
      ping: () =>
        errorResponse(429, 'rate_limit_exceeded', 'Rate limit exceeded. Try again later.', {
          headers: { 'Retry-After': '20' },
        }),
    },
    {
      name: '500 server error',
      title: 'Server error',
      text: /while verifying the key/i,
      inputInvalid: false,
      ping: () => errorResponse(500, 'internal_error', 'Internal server error'),
    },
    {
      name: 'network failure',
      title: 'Cannot reach the API',
      text: /could not reach the api/i,
      inputInvalid: false,
      ping: () => Promise.reject(new TypeError('Failed to fetch')),
    },
    {
      name: 'malformed 200 response',
      title: 'Unexpected response',
      text: /not with a key verification response/i,
      inputInvalid: false,
      ping: () => jsonResponse({ message: 'nope' }),
    },
  ] as const)(
    'keeps the old stored key and dialog open when an update fails with $name, without auto-retry',
    async ({ title, text, inputInvalid, ping }) => {
      mockBackend({ ping })
      render(<App />)

      fireEvent.click(getHeaderUpdateButton())
      typeApiKey('candidate-key')
      submitApiKey()

      const alert = await within(getDialog()).findByRole('alert')
      expect(within(alert).getByText(title)).toBeInTheDocument()
      expect(alert).toHaveTextContent(text)
      expect(storedKey()).toBe(API_KEY)
      expect(getDialog()).toBeInTheDocument()
      expect(getRestoreButton()).toBeInTheDocument()
      expect(fetchMock).toHaveBeenCalledTimes(1)

      const input = getKeyInput()
      expect(input).toHaveValue('candidate-key')
      if (inputInvalid) {
        expect(input).toHaveAttribute('aria-invalid', 'true')
      } else {
        expect(input).not.toHaveAttribute('aria-invalid')
      }

      await act(async () => {
        await Promise.resolve()
      })
      expect(fetchMock).toHaveBeenCalledTimes(1)
      expect(storedKey()).toBe(API_KEY)
    },
  )
})

describe('calculation 401 and session recovery', () => {
  it('clears the stored key, opens the dialog with "API key rejected", preserves the expression, and recovers after re-verification', async () => {
    mockBackend({
      calculate: (expression, init) => {
        const key = new Headers(init?.headers).get('X-API-Key')
        return key === NEW_KEY
          ? jsonResponse({ expression, result: 42 })
          : errorResponse(401, 'unauthorized', 'Missing or invalid API key')
      },
      ping: (key) =>
        key === NEW_KEY
          ? jsonResponse({ message: 'pong' })
          : errorResponse(401, 'unauthorized', 'Missing or invalid API key'),
    })
    render(<App />)

    const expressionInput = typeExpression('2 + 2')
    pressEnter()

    const dialog = await screen.findByRole('dialog')
    expect(dialog).toHaveAccessibleName('Enter your API key')
    const alert = within(dialog).getByRole('alert')
    expect(within(alert).getByText('API key rejected')).toBeInTheDocument()
    expect(alert).toHaveTextContent(/rejected the stored key/i)
    expect(alert).toHaveTextContent(/CALCULATOR_API_KEY/)
    expect(alert).toHaveTextContent(/removed from this browser session/i)
    expect(alert).toHaveTextContent(/Enter a valid key to continue/i)
    expect(alert).toHaveTextContent(/Update API key/)
    expect(within(alert).queryByText(/HTTP \d/)).not.toBeInTheDocument()

    // The stored key is cleared; the expression is preserved; no stale result-area
    // alert duplicates the dialog's error; the background is inert.
    expect(storedKey()).toBeNull()
    expect(expressionInput).toHaveValue('2 + 2')
    expect(screen.getByText('API key required')).toBeInTheDocument()
    expect(expressionInput.closest('[inert]')).not.toBeNull()
    expect(screen.getAllByRole('alert')).toHaveLength(1)
    expect(within(getResultRegion()).getByText('0')).toBeInTheDocument()
    expect(within(getResultRegion()).queryByText(/calculating/i)).not.toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(getExpressionInput()).not.toHaveAttribute('aria-invalid')

    // A rejected attempt in the dialog does not auto-retry; a verified new key recovers.
    typeApiKey(NEW_KEY)
    submitApiKey()
    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()

    expect(storedKey()).toBe(NEW_KEY)
    expect(screen.getByText('API key configured')).toBeInTheDocument()
    expect(expressionInput).toHaveValue('2 + 2')
    expect(document.activeElement).toBe(expressionInput)
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(getUrl(getFetchCall(1)[0])).toBe(PING_URL)
    expect(getRequestHeader('X-API-Key', 1)).toBe(NEW_KEY)
    expect(within(getResultRegion()).getByText('0')).toBeInTheDocument()

    // The preserved expression can be submitted immediately with the new key.
    pressEnter()
    const region = getResultRegion()
    expect(await within(region).findByText('42')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(getUrl(getFetchCall(2)[0])).toBe(CALCULATE_URL)
    expect(getRequestHeader('X-API-Key', 2)).toBe(NEW_KEY)
    expect(requestExpression(getRequestInit(2))).toBe('2 + 2')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('treats a 401 without an error envelope from calculate as an auth rejection and recovers', async () => {
    let calls = 0
    mockBackend({
      calculate: () => {
        calls += 1
        return calls === 1
          ? new Response('Unauthorized', {
              status: 401,
              statusText: 'Unauthorized',
              headers: { 'Content-Type': 'text/plain' },
            })
          : jsonResponse({ expression: '2 + 2', result: 4, cached: false })
      },
    })
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    const dialog = await screen.findByRole('dialog')
    expect(dialog).toHaveAccessibleName('Enter your API key')
    expect(within(dialog).getByRole('alert')).toHaveTextContent('API key rejected')
    expect(storedKey()).toBeNull()
    expect(getExpressionInput()).toHaveValue('2 + 2')
    expect(screen.getAllByRole('alert')).toHaveLength(1)

    typeApiKey(NEW_KEY)
    submitApiKey()
    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()
    expect(storedKey()).toBe(NEW_KEY)

    pressEnter()
    expect(await within(getResultRegion()).findByText('4')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(getRequestHeader('X-API-Key', 2)).toBe(NEW_KEY)
  })

  it('resets an open Update dialog to initial mode with the rejection error when an in-flight calculation returns 401', async () => {
    const pendingCalculation = deferred<Response>()
    let calculateCalls = 0
    mockBackend({
      calculate: () => {
        calculateCalls += 1
        return calculateCalls === 1
          ? pendingCalculation.promise
          : jsonResponse({ expression: '2 + 2', result: 16 })
      },
    })
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()
    expect(fetchMock).toHaveBeenCalledTimes(1)

    // The calculation is still in flight; open Update (prefilled with K3).
    fireEvent.click(getHeaderUpdateButton())
    expect(getDialog()).toHaveAccessibleName('Update API key')
    expect(getKeyInput()).toHaveValue(API_KEY)
    expect(document.body.style.overflow).toBe('hidden')

    // In-flight calculation returns 401 while the Update dialog is open.
    await act(async () => {
      pendingCalculation.resolve(errorResponse(401, 'unauthorized', 'Missing or invalid API key'))
    })

    // The dialog must be a fresh initial-mode request: empty field, error, focused input.
    await waitFor(() => expect(getDialog()).toHaveAccessibleName('Enter your API key'))
    const alert = getModalAlert()
    expect(within(alert).getByText('API key rejected')).toBeInTheDocument()
    expect(alert).toHaveTextContent(/Enter a valid key to continue/i)
    expect(alert).toHaveTextContent(/CALCULATOR_API_KEY/)
    expect(alert).toHaveTextContent(/Update API key/)
    expect(getKeyInput()).toHaveValue('')
    expect(getKeyInput()).not.toHaveAttribute('aria-invalid')
    expect(storedKey()).toBeNull()
    expect(screen.getByText('API key required')).toBeInTheDocument()
    expect(getExpressionInput()).toHaveValue('2 + 2')
    expect(screen.getAllByRole('alert')).toHaveLength(1)
    expect(document.body.style.overflow).toBe('hidden')
    await waitFor(() => expect(document.activeElement).toBe(getKeyInput()))
    expect(getSubmitButton()).toBeEnabled()
    expect(fetchMock).toHaveBeenCalledTimes(1)

    // Recovery works from the replaced dialog: verify the new key, then resubmit.
    typeApiKey(NEW_KEY)
    submitApiKey()
    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()
    expect(storedKey()).toBe(NEW_KEY)
    expect(getExpressionInput()).toHaveValue('2 + 2')

    pressEnter()
    expect(await within(getResultRegion()).findByText('16')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(getRequestHeader('X-API-Key', 1)).toBe(NEW_KEY)
    expect(getRequestHeader('X-API-Key', 2)).toBe(NEW_KEY)
  })

  it('aborts and ignores an in-flight update verification when a calculation 401 remounts the dialog', async () => {
    const pendingCalculation = deferred<Response>()
    const pendingVerification = deferred<Response>()
    let calculateCalls = 0
    let pingCalls = 0
    mockBackend({
      calculate: () => {
        calculateCalls += 1
        return calculateCalls === 1
          ? pendingCalculation.promise
          : jsonResponse({ expression: '2 + 2', result: 16 })
      },
      ping: () => {
        pingCalls += 1
        return pingCalls === 1 ? pendingVerification.promise : jsonResponse({ message: 'pong' })
      },
    })
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()
    fireEvent.click(getHeaderUpdateButton())
    // Submit the prefilled key; the update verification ping stays pending.
    submitApiKey()
    expect(getVerifyingButton()).toBeDisabled()
    expect(fetchMock).toHaveBeenCalledTimes(2)

    // The older calculation 401 arrives while the update ping is still in flight.
    await act(async () => {
      pendingCalculation.resolve(errorResponse(401, 'unauthorized', 'Missing or invalid API key'))
    })
    await waitFor(() => expect(getDialog()).toHaveAccessibleName('Enter your API key'))
    expect(getModalAlert()).toHaveTextContent('API key rejected')
    expect(getKeyInput()).toHaveValue('')
    expect(storedKey()).toBeNull()
    expect(getSubmitButton()).toBeEnabled()
    expect(within(getDialog()).queryByRole('button', { name: /verifying/i })).not.toBeInTheDocument()

    // The abandoned update verification resolves late: it must not close the
    // dialog, store anything, or replace the rejection error.
    await act(async () => {
      pendingVerification.resolve(jsonResponse({ message: 'pong' }))
      await Promise.resolve()
      await Promise.resolve()
    })
    expect(getDialog()).toHaveAccessibleName('Enter your API key')
    expect(getModalAlert()).toHaveTextContent('API key rejected')
    expect(getKeyInput()).toHaveValue('')
    expect(storedKey()).toBeNull()
    expect(screen.getByText('API key required')).toBeInTheDocument()
    expect(pingCalls).toBe(1)

    // Verifying a new key afterwards still works normally.
    typeApiKey(NEW_KEY)
    submitApiKey()
    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()
    expect(storedKey()).toBe(NEW_KEY)
    expect(pingCalls).toBe(2)

    pressEnter()
    expect(await within(getResultRegion()).findByText('16')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(4)
    expect(getRequestHeader('X-API-Key', 2)).toBe(NEW_KEY)
    expect(getRequestHeader('X-API-Key', 3)).toBe(NEW_KEY)
  })

  it('ignores a stale 401 from a superseded request instead of opening the dialog', async () => {
    const first = deferred<Response>()
    const second = deferred<Response>()
    let calls = 0
    mockBackend({
      calculate: () => {
        calls += 1
        return calls === 1 ? first.promise : second.promise
      },
    })
    render(<App />)

    typeExpression('(5 + 3) * 2')
    pressEnter()
    typeExpression('10 / (2 + 3)')
    pressEnter()

    await act(async () => {
      first.resolve(errorResponse(401, 'unauthorized', 'Missing or invalid API key'))
    })
    expect(queryDialog()).toBeNull()
    expect(storedKey()).toBe(API_KEY)
    expect(screen.getByText('API key configured')).toBeInTheDocument()

    await act(async () => {
      second.resolve(jsonResponse({ expression: '10 / (2 + 3)', result: 222.5 }))
    })
    const region = getResultRegion()
    expect(await within(region).findByText('222.5')).toBeInTheDocument()
    expect(queryDialog()).toBeNull()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
})

describe('result display', () => {
  it.each([
    ['zero', '0 - 0', '{"expression":"0 - 0","result":0}', '0'],
    ['a negative number', '2 - 6', '{"expression":"2 - 6","result":-4}', '-4'],
    [
      'a full-precision float',
      '0.1 + 0.2',
      '{"expression":"0.1 + 0.2","result":0.30000000000000004}',
      '0.30000000000000004',
    ],
    ['negative zero', '-0', '{"expression":"-0","result":-0}', '0'],
    ['a large exponent', '10 ^ 308', '{"expression":"10 ^ 308","result":1e308}', '1e+308'],
  ] as const)(
    'displays %s results exactly as returned by the API',
    async (_label, expression, rawBody, expected) => {
      mockCalculate(
        () =>
          new Response(rawBody, {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          }),
      )
      render(<App />)

      typeExpression(expression)
      pressEnter()

      const region = getResultRegion()
      expect(await within(region).findByText(expected)).toBeInTheDocument()
      expect(region).toHaveAttribute('aria-busy', 'false')
      expect(fetchMock).toHaveBeenCalledTimes(1)
      expect(getRequestHeader('X-API-Key')).toBe(API_KEY)
      expect(document.body.textContent).not.toContain(API_KEY)
    },
  )

  it.each([
    ['a cache miss', '{"expression":"2 + 2","result":4,"cached":false}'],
    ['a cache hit', '{"expression":"2 + 2","result":4,"cached":true}'],
    ['a cache hit whose cached field is malformed', '{"expression":"2 + 2","result":4,"cached":"yes"}'],
  ] as const)('renders the API result for %s (additive cached field is ignored)', async (_label, rawBody) => {
    mockCalculate(
      () =>
        new Response(rawBody, {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }),
    )
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    const region = getResultRegion()
    expect(await within(region).findByText('4')).toBeInTheDocument()
    // The UI intentionally does not surface cache state; the field is tolerated
    // (even when malformed) because the parser reads only expression and result.
    expect(region).not.toHaveTextContent(/cached/i)
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(getRequestHeader('X-API-Key')).toBe(API_KEY)
  })

  it('auto-scales long results with the design.md sizes (46px, 36px, 28px, 22px)', async () => {
    mockCalculate((expression) => jsonResponse({ expression, result: Number(expression) }))
    render(<App />)

    const cases: Array<[string, string]> = [
      ['12345678', ''],
      ['123456789', 'result-value--36'],
      ['123456789012', 'result-value--28'],
      ['123456789012345', 'result-value--22'],
    ]
    const region = getResultRegion()
    for (const [expression, expectedClass] of cases) {
      typeExpression(expression)
      pressEnter()
      const result = await within(region).findByText(expression)
      expect(result).toHaveClass('result-value')
      if (expectedClass) {
        expect(result).toHaveClass(expectedClass)
      } else {
        expect(result).not.toHaveClass('result-value--36', 'result-value--28', 'result-value--22')
      }
      expect(result).toHaveAttribute('title', expression)
    }
    expect(fetchMock).toHaveBeenCalledTimes(4)
  })

  it('replaces the previous result when the same expression is submitted again', async () => {
    let calls = 0
    mockCalculate((expression) => {
      calls += 1
      return jsonResponse({ expression, result: calls === 1 ? 4 : 5 })
    })
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()
    const region = getResultRegion()
    expect(await within(region).findByText('4')).toBeInTheDocument()

    pressEnter()
    expect(await within(region).findByText('5')).toBeInTheDocument()
    expect(within(region).queryByText('4')).not.toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
})

describe('request lifecycle', () => {
  it('aborts an in-flight request on unmount and ignores the late response', async () => {
    const pending = deferred<Response>()
    let capturedSignal: AbortSignal | undefined
    mockCalculate((_expression, init) => {
      capturedSignal = init?.signal ?? undefined
      return pending.promise
    })
    const { unmount } = render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    await waitFor(() => expect(capturedSignal).toBeInstanceOf(AbortSignal))
    expect(capturedSignal?.aborted).toBe(false)
    expect(fetchMock).toHaveBeenCalledTimes(1)

    unmount()
    expect(capturedSignal?.aborted).toBe(true)

    await act(async () => {
      pending.resolve(jsonResponse({ expression: '2 + 2', result: 4 }))
    })
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('ignores a stale response when a newer submit supersedes an in-flight request', async () => {
    const first = deferred<Response>()
    const second = deferred<Response>()
    const signals: Array<AbortSignal | undefined> = []
    mockCalculate((_expression, init) => {
      signals.push(init?.signal ?? undefined)
      return signals.length === 1 ? first.promise : second.promise
    })
    render(<App />)

    typeExpression('(5 + 3) * 2')
    pressEnter()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(signals[0]?.aborted).toBe(false)

    typeExpression('10 / (2 + 3)')
    pressEnter()
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(signals[0]?.aborted).toBe(true)
    expect(signals[1]?.aborted).toBe(false)

    const region = getResultRegion()
    await act(async () => {
      second.resolve(jsonResponse({ expression: '10 / (2 + 3)', result: 222.5 }))
    })
    expect(await within(region).findByText('222.5')).toBeInTheDocument()

    await act(async () => {
      first.resolve(jsonResponse({ expression: '(5 + 3) * 2', result: 111.5 }))
    })
    expect(within(region).queryByText('111.5')).not.toBeInTheDocument()
    expect(within(region).getByText('222.5')).toBeInTheDocument()
    expect(getExpressionInput()).toHaveValue('10 / (2 + 3)')
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('cancels an in-flight request and returns to idle when the expression is edited', async () => {
    const pending = deferred<Response>()
    let capturedSignal: AbortSignal | undefined
    let calls = 0
    mockCalculate((expression, init) => {
      calls += 1
      if (calls === 1) {
        capturedSignal = init?.signal ?? undefined
        return pending.promise
      }
      return jsonResponse({ expression, result: 7 })
    })
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()
    const region = getResultRegion()
    expect(await within(region).findByText(/calculating/i)).toBeInTheDocument()
    expect(capturedSignal).toBeInstanceOf(AbortSignal)
    expect(capturedSignal?.aborted).toBe(false)

    typeExpression('3 + 3')
    expect(capturedSignal?.aborted).toBe(true)
    expect(within(region).queryByText(/calculating/i)).not.toBeInTheDocument()
    expect(within(region).getByText('0')).toBeInTheDocument()
    expect(region).toHaveAttribute('aria-busy', 'false')

    // A late response for the abandoned expression must not surface.
    await act(async () => {
      pending.resolve(jsonResponse({ expression: '2 + 2', result: 4 }))
    })
    expect(within(region).queryByText('4')).not.toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()

    // The edited expression can be submitted cleanly and gets a fresh response.
    pressEnter()
    expect(await within(region).findByText('7')).toBeInTheDocument()
    expect(lastRequestBody()).toEqual({ expression: '3 + 3' })
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('ignores an AbortError from a superseded request', async () => {
    const first = deferred<Response>()
    const second = deferred<Response>()
    let calls = 0
    mockCalculate(() => {
      calls += 1
      return calls === 1 ? first.promise : second.promise
    })
    render(<App />)

    typeExpression('(5 + 3) * 2')
    pressEnter()
    typeExpression('10 / (2 + 3)')
    pressEnter()

    await act(async () => {
      first.reject(new DOMException('The request was aborted.', 'AbortError'))
    })
    const region = getResultRegion()
    expect(within(region).getByText(/calculating/i)).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()

    await act(async () => {
      second.resolve(jsonResponse({ expression: '10 / (2 + 3)', result: 222.5 }))
    })
    expect(await within(region).findByText('222.5')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('cancels an in-flight request and clears stale state when the key is replaced mid-flight', async () => {
    const pending = deferred<Response>()
    let capturedSignal: AbortSignal | undefined
    let calls = 0
    mockBackend({
      calculate: (_expression, init) => {
        calls += 1
        if (calls === 1) {
          capturedSignal = init?.signal ?? undefined
          return pending.promise
        }
        return jsonResponse({ expression: '2 + 2', result: 99 })
      },
      ping: () => jsonResponse({ message: 'pong' }),
    })
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()
    const region = getResultRegion()
    expect(await within(region).findByText(/calculating/i)).toBeInTheDocument()
    expect(capturedSignal?.aborted).toBe(false)

    fireEvent.click(getHeaderUpdateButton())
    typeApiKey(NEW_KEY)
    submitApiKey()
    await waitForDialogClosed()
    await waitForFocusAndScrollRestored()

    // The key change clears stale calculation state and aborts the old request.
    await waitFor(() => expect(capturedSignal?.aborted).toBe(true))
    expect(within(region).queryByText(/calculating/i)).not.toBeInTheDocument()
    expect(within(region).getByText('0')).toBeInTheDocument()
    expect(getExpressionInput()).toHaveValue('2 + 2')
    expect(storedKey()).toBe(NEW_KEY)

    await act(async () => {
      pending.resolve(jsonResponse({ expression: '2 + 2', result: 4 }))
    })
    expect(within(region).queryByText('4')).not.toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })
})

describe('input focus and keyboard behaviour', () => {
  it('does not autofocus or move focus into the field on coarse-pointer (touch) devices', async () => {
    vi.stubGlobal(
      'matchMedia',
      vi.fn((query: string) => ({
        matches: query === '(pointer: coarse)',
        media: query,
        onchange: null,
        addListener: vi.fn(),
        removeListener: vi.fn(),
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
        dispatchEvent: vi.fn(),
      })),
    )
    mockCalculate()
    render(<App />)

    const input = getExpressionInput()
    expect(document.activeElement).not.toBe(input)

    pressKey('7')
    expect(input).toHaveValue('7')
    expect(document.activeElement).not.toBe(input)

    // Backspace with the caret at 0 must not pull focus into the field either.
    input.setSelectionRange(0, 0)
    fireEvent.click(within(getKeypad()).getByRole('button', { name: 'Backspace' }))
    expect(input).toHaveValue('7')
    expect(document.activeElement).not.toBe(input)

    typeExpression('(5 + 3) * 2')
    pressEnter()
    expect(input).toHaveValue('(5 + 3) * 2')
    expect(document.activeElement).not.toBe(input)
    const region = getResultRegion()
    expect(await within(region).findByText('16')).toBeInTheDocument()

    // Clear resets without focusing the field (and without popping a keyboard).
    fireEvent.click(within(getKeypad()).getByRole('button', { name: 'Clear' }))
    expect(input).toHaveValue('')
    expect(document.activeElement).not.toBe(input)
    expect(within(region).getByText('0')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('leaves focus on a keyboard-focused keypad key when Backspace has nothing to delete', () => {
    mockCalculate()
    render(<App />)

    const backspace = within(getKeypad()).getByRole('button', { name: 'Backspace' })
    backspace.focus()
    expect(document.activeElement).toBe(backspace)

    fireEvent.click(backspace)

    expect(getExpressionInput()).toHaveValue('')
    expect(document.activeElement).toBe(backspace)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('keeps focus in the field for mouse key presses but not for touch taps', () => {
    mockCalculate()
    render(<App />)

    const multiply = within(getKeypad()).getByRole('button', { name: 'Multiply' })

    const mousePress = createEvent.pointerDown(multiply, { pointerType: 'mouse' })
    fireEvent(multiply, mousePress)
    expect(mousePress.defaultPrevented).toBe(true)

    const touchPress = createEvent.pointerDown(multiply, { pointerType: 'touch' })
    fireEvent(multiply, touchPress)
    expect(touchPress.defaultPrevented).toBe(false)
  })

  it('ignores IME composition and modified = shortcuts while plain Enter submits without a newline', async () => {
    mockCalculate()
    render(<App />)

    const input = typeExpression('2 + 2')

    const composing = createEvent.keyDown(input, { key: 'Enter', isComposing: true })
    fireEvent(input, composing)
    expect(composing.defaultPrevented).toBe(false)
    expect(fetchMock).not.toHaveBeenCalled()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()

    for (const modifier of [{ ctrlKey: true }, { metaKey: true }, { altKey: true }]) {
      const modifiedEquals = createEvent.keyDown(input, { key: '=', ...modifier })
      fireEvent(input, modifiedEquals)
      expect(modifiedEquals.defaultPrevented).toBe(false)
      expect(fetchMock).not.toHaveBeenCalled()
    }

    const enter = createEvent.keyDown(input, { key: 'Enter' })
    fireEvent(input, enter)
    expect(enter.defaultPrevented).toBe(true)
    expect(await within(getResultRegion()).findByText('16')).toBeInTheDocument()
    expect(input).toHaveValue('2 + 2')
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(getRequestHeader('X-API-Key')).toBe(API_KEY)
  })
})
