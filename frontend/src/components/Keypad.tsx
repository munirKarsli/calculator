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
 * Expression keypad. Keys insert literal tokens only — no key evaluates math.
 * Layout (5 columns):
 *   (  )  sqrt(  %  ^
 *   7  8  9     /  ⌫
 *   4  5  6     *  Clear
 *   1  2  3     -  +
 *   0 (wide)    .  = (wide)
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
    <div role="group" aria-label="Calculator keypad" className="grid grid-cols-5 gap-1.5 sm:gap-2">
      <KeyButton
        variant="function"
        ariaLabel="Open parenthesis"
        title="Insert ("
        onPress={() => onInsert('(')}
      >
        (
      </KeyButton>
      <KeyButton
        variant="function"
        ariaLabel="Close parenthesis"
        title="Insert )"
        onPress={() => onInsert(')')}
      >
        )
      </KeyButton>
      <KeyButton
        variant="function"
        ariaLabel="Square root"
        title="Insert sqrt("
        onPress={() => onInsert('sqrt(')}
      >
        <span className="text-[12px] sm:text-[13px]">sqrt(</span>
      </KeyButton>
      <KeyButton
        variant="operator"
        ariaLabel="Percent"
        title="Insert %"
        onPress={() => onInsert('%')}
      >
        %
      </KeyButton>
      <KeyButton
        variant="operator"
        ariaLabel="Power"
        title="Insert ^"
        onPress={() => onInsert('^')}
      >
        ^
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
      <KeyButton variant="operator" ariaLabel="Divide" title="Insert /" onPress={() => onInsert('/')}>
        /
      </KeyButton>
      <KeyButton variant="utility" ariaLabel="Backspace" title="Delete the character before the cursor" onPress={onBackspace}>
        <BackspaceIcon className="h-5 w-5" />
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
      <KeyButton
        variant="operator"
        ariaLabel="Multiply"
        title="Insert *"
        onPress={() => onInsert('*')}
      >
        *
      </KeyButton>
      <KeyButton
        variant="clear"
        ariaLabel="Clear"
        title="Clear the expression and result"
        onPress={onClear}
      >
        Clear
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
      <KeyButton variant="operator" ariaLabel="Subtract" title="Insert -" onPress={() => onInsert('-')}>
        -
      </KeyButton>
      <KeyButton variant="operator" ariaLabel="Add" title="Insert +" onPress={() => onInsert('+')}>
        +
      </KeyButton>

      <KeyButton ariaLabel="0" className="col-span-2" onPress={() => onInsert('0')}>
        0
      </KeyButton>
      <KeyButton
        ariaLabel="Decimal point"
        title="Insert ."
        onPress={() => onInsert('.')}
      >
        .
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
        className="col-span-2"
      >
        <span aria-hidden="true">=</span>
      </KeyButton>
    </div>
  )
}
