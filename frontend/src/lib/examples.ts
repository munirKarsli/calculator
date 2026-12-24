/**
 * One-click example expressions. They cover parentheses, division, square
 * roots, powers, and mixed precedence — and are pure data: the app only sends
 * them to the API as strings.
 */
export const EXAMPLE_EXPRESSIONS = [
  '(5 + 3) * 2',
  '10 / (2 + 3)',
  'sqrt(25) + 5',
  '2 ^ 3 + 10',
  '(15 + 5) / 2',
] as const
