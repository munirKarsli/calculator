import { BackspaceIcon } from './Icons'
import { KeyButton } from './KeyButton'

export interface KeypadProps {
  /** Inserts a literal token at the current caret position. */
  onInsert: (token: string) => void
  onBackspace: () => void
  onClear: () => void
  onCalculate: () => void
  isCalculating: boolean
  /** True while the expression has a local syntax/empty error; Calculate stays disabled until it is fixed. */
  isExpressionInvalid?: boolean
}

/**
 * Expression keypad, 4 columns with circular 57px keys (>= 48px touch targets).
 * Keys insert literal tokens only; no key evaluates math.
 *
 *   C   (   )   backspace
 *   7   8   9   ÷
 *   4   5   6   ×
 *   1   2   3   −
 *   0   .   %   +
 *   sqrt(  ^   = (wide)
 */
export function Keypad({
  onInsert,
  onBackspace,
  onClear,
  onCalculate,
  isCalculating,
  isExpressionInvalid = false,
}: KeypadProps) {
  return (
    <div role="group" aria-label="Calculator keypad" className="keypad">
      <KeyButton
        variant="destructive"
        ariaLabel="Clear"
        title="Clear the expression and result"
        onPress={onClear}
      >
        C
      </KeyButton>
      <KeyButton
        variant="accent"
        ariaLabel="Open parenthesis"
        title="Insert ("
        onPress={() => onInsert('(')}
      >
        (
      </KeyButton>
      <KeyButton
        variant="accent"
        ariaLabel="Close parenthesis"
        title="Insert )"
        onPress={() => onInsert(')')}
      >
        )
      </KeyButton>
      <KeyButton
        ariaLabel="Backspace"
        title="Delete the character before the cursor"
        onPress={onBackspace}
      >
        <BackspaceIcon />
      </KeyButton>

      <KeyButton ariaLabel="7" onPress={() => onInsert('7')}>
        7
      </KeyButton>
      <KeyButton ariaLabel="8" onPress={() => onInsert('8')}>
        8
      </KeyButton>
      <KeyButton ariaLabel="9" onPress={() => onInsert('9')}>
        9
      </KeyButton>
      <KeyButton variant="accent" ariaLabel="Divide" title="Insert /" onPress={() => onInsert('/')}>
        ÷
      </KeyButton>

      <KeyButton ariaLabel="4" onPress={() => onInsert('4')}>
        4
      </KeyButton>
      <KeyButton ariaLabel="5" onPress={() => onInsert('5')}>
        5
      </KeyButton>
      <KeyButton ariaLabel="6" onPress={() => onInsert('6')}>
        6
      </KeyButton>
      <KeyButton variant="accent" ariaLabel="Multiply" title="Insert *" onPress={() => onInsert('*')}>
        ×
      </KeyButton>

      <KeyButton ariaLabel="1" onPress={() => onInsert('1')}>
        1
      </KeyButton>
      <KeyButton ariaLabel="2" onPress={() => onInsert('2')}>
        2
      </KeyButton>
      <KeyButton ariaLabel="3" onPress={() => onInsert('3')}>
        3
      </KeyButton>
      <KeyButton variant="accent" ariaLabel="Subtract" title="Insert -" onPress={() => onInsert('-')}>
        −
      </KeyButton>

      <KeyButton ariaLabel="0" onPress={() => onInsert('0')}>
        0
      </KeyButton>
      <KeyButton ariaLabel="Decimal point" title="Insert ." onPress={() => onInsert('.')}>
        .
      </KeyButton>
      <KeyButton variant="accent" ariaLabel="Percent" title="Insert %" onPress={() => onInsert('%')}>
        %
      </KeyButton>
      <KeyButton variant="accent" ariaLabel="Add" title="Insert +" onPress={() => onInsert('+')}>
        +
      </KeyButton>

      <KeyButton
        variant="accent"
        compact
        ariaLabel="Square root"
        title="Insert sqrt("
        onPress={() => onInsert('sqrt(')}
      >
        sqrt(
      </KeyButton>
      <KeyButton variant="accent" ariaLabel="Power" title="Insert ^" onPress={() => onInsert('^')}>
        ^
      </KeyButton>
      <KeyButton
        variant="primary"
        ariaLabel="Calculate"
        title={
          isExpressionInvalid
            ? 'Fix the expression to calculate'
            : isCalculating
              ? 'Calculating…'
              : 'Calculate (Enter)'
        }
        onPress={onCalculate}
        disabled={isCalculating || isExpressionInvalid}
        className="key--wide"
      >
        <span aria-hidden="true">=</span>
      </KeyButton>
    </div>
  )
}
