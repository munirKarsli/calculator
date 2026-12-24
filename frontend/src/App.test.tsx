import { act, createEvent, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App'

const BASE_URL = 'http://localhost:8080'
const API_KEY = 'test-calculator-key'
const CALCULATE_URL = `${BASE_URL}/api/v1/calculate`

const REQUIRED_EXAMPLES = [
  '(5 + 3) * 2',
  '10 / (2 + 3)',
  'sqrt(25) + 5',
  '2 ^ 3 + 10',
  '(15 + 5) / 2',
] as const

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
    status: 400,
    code: 'invalid_expression',
    title: 'Invalid expression',
    message: "Unexpected token ')' at position 6",
    inputInvalid: true,
  },
  {
    status: 400,
    code: 'division_by_zero',
    title: 'Division by zero',
    message: 'Division by zero at position 3',
    inputInvalid: true,
  },
  {
    status: 400,
    code: 'domain_error',
    title: 'Math domain error',
    message: 'Negative base requires an integer exponent at position 6',
    inputInvalid: true,
  },
  {
    status: 400,
    code: 'numeric_overflow',
    title: 'Number too large',
    message: 'Numeric overflow at position 4',
    inputInvalid: true,
  },
  {
    status: 400,
    code: 'invalid_request',
    title: 'Request rejected',
    message: 'The "expression" field is required',
    inputInvalid: false,
  },
  {
    status: 413,
    code: 'payload_too_large',
    title: 'Expression too long',
    message: 'Request body is too large',
    inputInvalid: true,
  },
  {
    status: 415,
    code: 'unsupported_media_type',
    title: 'Unsupported request format',
    message: 'Content-Type must be application/json',
    inputInvalid: false,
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

function mockCalculate(handler?: CalculateHandler) {
  const route: CalculateHandler = handler ?? ((expression) => jsonResponse({ expression, result: 16 }))

  fetchMock.mockImplementation(async (input, init) => {
    const url = getUrl(input)
    if (url !== CALCULATE_URL || init?.method !== 'POST') {
      throw new Error(`Unexpected request in test: ${init?.method ?? 'GET'} ${url}`)
    }
    return route(requestExpression(init), init)
  })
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

function pressKey(name: string | RegExp): void {
  fireEvent.click(within(getKeypad()).getByRole('button', { name }))
}

function getResultRegion(): HTMLElement {
  return screen.getByRole('status')
}

function getExampleButton(expression: string): HTMLElement {
  return screen.getByRole('button', { name: `Use example: ${expression}` })
}

beforeEach(() => {
  vi.stubEnv('VITE_API_BASE_URL', BASE_URL)
  vi.stubEnv('VITE_CALCULATOR_API_KEY', API_KEY)
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
})

describe('calculator page', () => {
  it('renders one h1, landmarks, the expression field, full keypad, examples, and the demo-key disclosure', () => {
    mockCalculate()
    render(<App />)

    const headings = screen.getAllByRole('heading', { level: 1 })
    expect(headings).toHaveLength(1)
    expect(headings[0]).toHaveTextContent(/expressions in\./i)
    expect(headings[0]).toHaveTextContent(/answers out\./i)

    expect(screen.getByRole('banner')).toBeInTheDocument()
    expect(screen.getByRole('main')).toBeInTheDocument()
    expect(screen.getByRole('contentinfo')).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 2, name: 'Try an example' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 2, name: 'How it works' })).toBeInTheDocument()

    const skipLink = screen.getByRole('link', { name: /skip to content/i })
    expect(skipLink).toHaveAttribute('href', '#main')
    expect(document.getElementById('main')).toBeInTheDocument()

    const input = getExpressionInput()
    expect(input).toHaveAttribute('placeholder', 'e.g. (5 + 3) * 2')
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint')
    expect(document.activeElement).toBe(input)

    const keypad = getKeypad()
    expect(within(keypad).getAllByRole('button')).toHaveLength(KEYPAD_BUTTON_NAMES.length)
    for (const name of KEYPAD_BUTTON_NAMES) {
      expect(within(keypad).getByRole('button', { name })).toBeInTheDocument()
    }

    for (const example of REQUIRED_EXAMPLES) {
      expect(getExampleButton(example)).toBeInTheDocument()
    }
    expect(screen.getAllByRole('button', { name: /^use example:/i })).toHaveLength(5)

    const region = getResultRegion()
    expect(region).toHaveAttribute('aria-live', 'polite')
    expect(region).toHaveAttribute('aria-busy', 'false')
    expect(within(region).getByText(/your answer will appear here/i)).toBeInTheDocument()

    const text = document.body.textContent ?? ''
    expect(text).toMatch(/VITE_CALCULATOR_API_KEY/)
    expect(text).toMatch(/not a secret/i)
    expect(text).toMatch(/visible to anyone/i)
    expect(text).not.toContain(API_KEY)

    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('submits with Enter, sends the exact expression, and shows the API result instead of local math', async () => {
    // The real answer to (5 + 3) * 2 is 16; the mocked API deliberately returns
    // 987.5. Seeing 987.5 proves the displayed result comes from the API and is
    // never computed in the browser.
    mockCalculate((expression) => jsonResponse({ expression, result: 987.5 }))
    render(<App />)

    const input = typeExpression('(5 + 3) * 2')
    pressEnter()

    const region = getResultRegion()
    expect(await within(region).findByText('987.5')).toBeInTheDocument()
    expect(within(region).getByText('(5 + 3) * 2')).toBeInTheDocument()
    expect(within(region).getByText(/from go api/i)).toBeInTheDocument()
    expect(within(region).getByText(/evaluated/i)).toBeInTheDocument()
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
    expect(region.textContent).toContain(rawExpression)
  })

  it('submits with the Calculate (=) button', async () => {
    mockCalculate((expression) => jsonResponse({ expression, result: 42 }))
    render(<App />)

    typeExpression('6 * 7')
    fireEvent.click(screen.getByRole('button', { name: 'Calculate' }))

    const region = getResultRegion()
    expect(await within(region).findByText('42')).toBeInTheDocument()
    expect(lastRequestBody()).toEqual({ expression: '6 * 7' })
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('treats the keyboard = key as submit without inserting it', async () => {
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

  it.each([
    ['(5 + 3) * 2', 16.5],
    ['10 / (2 + 3)', 2.5],
    ['sqrt(25) + 5', 10.5],
    ['2 ^ 3 + 10', 18.5],
    ['(15 + 5) / 2', 10.25],
  ] as const)(
    'clicking the example "%s" fills the field and calculates through the API',
    async (expression, apiResult) => {
      mockCalculate((submitted) => jsonResponse({ expression: submitted, result: apiResult }))
      render(<App />)

      fireEvent.click(getExampleButton(expression))

      const region = getResultRegion()
      expect(await within(region).findByText(String(apiResult))).toBeInTheDocument()
      const input = getExpressionInput()
      expect(input).toHaveValue(expression)
      expect(input.selectionStart).toBe(expression.length)
      expect(within(region).getByText(expression)).toBeInTheDocument()
      expect(lastRequestBody()).toEqual({ expression })
      expect(fetchMock).toHaveBeenCalledTimes(1)
    },
  )

  it('inserts every digit and the decimal point from the keypad without calculating', () => {
    mockCalculate()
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
    mockCalculate()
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

  it('inserts at the caret, deletes selection-aware with backspace, and clears', () => {
    mockCalculate()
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

  it('clears a previous result or error as soon as the expression is edited', async () => {
    mockCalculate((expression) =>
      expression === 'bad'
        ? errorResponse(400, 'invalid_expression', 'Unexpected token at position 2')
        : jsonResponse({ expression, result: 4 }),
    )
    render(<App />)

    const region = getResultRegion()
    typeExpression('2 + 2')
    pressEnter()
    expect(await within(region).findByText('4')).toBeInTheDocument()

    typeExpression('3 + 3')
    expect(within(region).queryByText('4')).not.toBeInTheDocument()
    expect(within(region).getByText(/your answer will appear here/i)).toBeInTheDocument()

    typeExpression('bad')
    pressEnter()
    expect(await screen.findByRole('alert')).toBeInTheDocument()

    typeExpression('bad!')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(within(region).getByText(/your answer will appear here/i)).toBeInTheDocument()
    expect(getExpressionInput()).not.toHaveAttribute('aria-invalid')
    expect(getExpressionInput()).toHaveAttribute('aria-describedby', 'expression-input-hint')
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('resets the expression, result, and error with Clear', async () => {
    mockCalculate((expression) =>
      expression === 'bad'
        ? errorResponse(400, 'division_by_zero', 'Division by zero at position 3')
        : jsonResponse({ expression, result: 4 }),
    )
    render(<App />)

    const input = getExpressionInput()
    const region = getResultRegion()

    typeExpression('2 + 2')
    pressEnter()
    expect(await within(region).findByText('4')).toBeInTheDocument()

    pressKey('Clear')
    expect(input).toHaveValue('')
    expect(within(region).queryByText('4')).not.toBeInTheDocument()
    expect(within(region).getByText(/your answer will appear here/i)).toBeInTheDocument()

    typeExpression('bad')
    pressEnter()
    expect(await screen.findByRole('alert')).toBeInTheDocument()

    pressKey('Clear')
    expect(input).toHaveValue('')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(within(region).getByText(/your answer will appear here/i)).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
})

describe('calculation errors', () => {
  it.each(ERROR_CASES)(
    'shows "$title" for HTTP $status $code with the backend message verbatim',
    async ({ status: httpStatus, code, title, message, inputInvalid }) => {
      mockCalculate(() => errorResponse(httpStatus, code, message))
      render(<App />)

      typeExpression('(1+2))')
      pressEnter()

      const alert = await screen.findByRole('alert')
      expect(within(alert).getByText(title)).toBeInTheDocument()
      expect(within(alert).getByText(message)).toBeInTheDocument()
      expect(within(alert).getByText(`HTTP ${httpStatus}`)).toBeInTheDocument()
      expect(within(alert).getByText(code)).toBeInTheDocument()
      const status = screen.getByRole('status')
      expect(status).toHaveAttribute('aria-busy', 'false')
      // The assertive error alert is a sibling of the polite status region, not nested inside it.
      expect(status).not.toContainElement(alert)
      expect(alert).toHaveAttribute('id', 'calculation-error')
      // Only expression-level failures mark the field invalid; all errors describe it.
      const input = getExpressionInput()
      expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
      if (inputInvalid) {
        expect(input).toHaveAttribute('aria-invalid', 'true')
      } else {
        expect(input).not.toHaveAttribute('aria-invalid')
      }
      expect(fetchMock).toHaveBeenCalledTimes(1)
      expect(document.body.textContent).not.toContain(API_KEY)
    },
  )

  it('shows API-key guidance when the API returns 401', async () => {
    mockCalculate(() => errorResponse(401, 'unauthorized', 'Missing or invalid API key'))
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('API key rejected')).toBeInTheDocument()
    expect(
      within(alert).getByText(
        /VITE_CALCULATOR_API_KEY in frontend\/\.env matches CALCULATOR_API_KEY in backend\/\.env/i,
      ),
    ).toBeInTheDocument()
    expect(alert).toHaveTextContent(/restart the Vite dev server/i)
    expect(within(alert).getByText('HTTP 401')).toBeInTheDocument()
    expect(within(alert).getByText('unauthorized')).toBeInTheDocument()
    expect(document.body.textContent).not.toContain(API_KEY)
    // An auth failure is not the expression's fault: describe it, do not mark the field invalid.
    const input = getExpressionInput()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
  })

  it('shows the rate-limit message with a Try again in Ns hint on 429', async () => {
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
    expect(within(alert).getByText('HTTP 429')).toBeInTheDocument()
    expect(within(alert).getByText('rate_limit_exceeded')).toBeInTheDocument()
    const input = getExpressionInput()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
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
    expect(within(alert).getByText('HTTP 429')).toBeInTheDocument()
    expect(within(alert).getByText('rate_limit_exceeded')).toBeInTheDocument()
  })

  it('falls back to a wait hint on 429 without Retry-After, then recovers on retry', async () => {
    let calls = 0
    mockCalculate((expression) => {
      calls += 1
      return calls === 1
        ? errorResponse(429, 'rate_limit_exceeded', 'Rate limit exceeded. Try again later.')
        : jsonResponse({ expression, result: 4 })
    })
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Rate limit reached')).toBeInTheDocument()
    expect(within(alert).getByText(/wait a moment, then try again/i)).toBeInTheDocument()
    expect(within(alert).getByText('HTTP 429')).toBeInTheDocument()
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
    expect(within(region).getByText('2 + 2')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('shows a server-error message for 500 responses', async () => {
    mockCalculate(() => errorResponse(500, 'internal_error', 'Internal server error'))
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('Server error')).toBeInTheDocument()
    expect(alert).toHaveTextContent(/unexpected error while evaluating/i)
    expect(alert).toHaveTextContent(/server-side problem/i)
    expect(within(alert).getByText('HTTP 500')).toBeInTheDocument()
    expect(within(alert).getByText('internal_error')).toBeInTheDocument()
    const input = getExpressionInput()
    expect(input).not.toHaveAttribute('aria-invalid')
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
    expect(within(alert).getByText('HTTP 200')).toBeInTheDocument()
    expect(within(alert).getByText('invalid_response')).toBeInTheDocument()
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
    expect(within(alert).getByText('network_error')).toBeInTheDocument()
    expect(within(alert).queryByText('HTTP 0')).not.toBeInTheDocument()
    const input = getExpressionInput()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('shows configuration guidance without calling the API when the key is missing', async () => {
    vi.stubEnv('VITE_CALCULATOR_API_KEY', '')
    mockCalculate()
    render(<App />)

    typeExpression('2 + 2')
    pressEnter()

    const alert = await screen.findByRole('alert')
    expect(within(alert).getByText('API key not configured')).toBeInTheDocument()
    expect(within(alert).getByText(/copy frontend\/\.env\.example/i)).toBeInTheDocument()
    expect(alert).toHaveTextContent(/set VITE_CALCULATOR_API_KEY/i)
    expect(alert).toHaveTextContent(/restart the Vite dev server/i)
    expect(within(alert).getByText('missing_api_key')).toBeInTheDocument()
    const input = getExpressionInput()
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('rejects an empty or whitespace-only submit client-side without calling the API', async () => {
    mockCalculate()
    render(<App />)

    const input = getExpressionInput()
    fireEvent.click(screen.getByRole('button', { name: 'Calculate' }))
    const firstAlert = await screen.findByRole('alert')
    expect(within(firstAlert).getByText('Enter an expression')).toBeInTheDocument()
    expect(firstAlert).toHaveTextContent(/type a calculation first/i)
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint calculation-error')
    expect(fetchMock).not.toHaveBeenCalled()

    typeExpression('   ')
    expect(input).not.toHaveAttribute('aria-invalid')
    expect(input).toHaveAttribute('aria-describedby', 'expression-input-hint')
    pressEnter()
    const secondAlert = await screen.findByRole('alert')
    expect(within(secondAlert).getByText('Enter an expression')).toBeInTheDocument()
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(fetchMock).not.toHaveBeenCalled()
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
      expect(within(region).getByText(expression)).toBeInTheDocument()
      expect(region).toHaveAttribute('aria-busy', 'false')
      expect(fetchMock).toHaveBeenCalledTimes(1)
      expect(document.body.textContent).not.toContain(API_KEY)
    },
  )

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

  it('ignores a stale response when a newer example supersedes an in-flight request', async () => {
    const first = deferred<Response>()
    const second = deferred<Response>()
    const signals: Array<AbortSignal | undefined> = []
    mockCalculate((_expression, init) => {
      signals.push(init?.signal ?? undefined)
      return signals.length === 1 ? first.promise : second.promise
    })
    render(<App />)

    fireEvent.click(getExampleButton('(5 + 3) * 2'))
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(signals[0]?.aborted).toBe(false)

    fireEvent.click(getExampleButton('10 / (2 + 3)'))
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
    expect(within(region).getByText(/your answer will appear here/i)).toBeInTheDocument()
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
    expect(within(region).getByText('3 + 3')).toBeInTheDocument()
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

    fireEvent.click(getExampleButton('(5 + 3) * 2'))
    fireEvent.click(getExampleButton('10 / (2 + 3)'))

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

    fireEvent.click(getExampleButton('(5 + 3) * 2'))
    expect(input).toHaveValue('(5 + 3) * 2')
    expect(document.activeElement).not.toBe(input)
    const region = getResultRegion()
    expect(await within(region).findByText('16')).toBeInTheDocument()

    // Clear resets without focusing the field (and without popping a keyboard).
    fireEvent.click(within(getKeypad()).getByRole('button', { name: 'Clear' }))
    expect(input).toHaveValue('')
    expect(document.activeElement).not.toBe(input)
    expect(within(region).getByText(/your answer will appear here/i)).toBeInTheDocument()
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
  })
})
