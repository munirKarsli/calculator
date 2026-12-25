---
name: Minimalist Flat-Tactile Design System
version: 1.0.0
description: A reusable Light & Dark mode UI design system featuring soft ambient container elevation, Inter typography with tabular numerals, and crisp dual-bordered flat circular controls with zero press compression. Intended to be applied to any single utility or calculator application.
tokens:
  colors:
    canvas: "#9BE7A4"
    primary: "#20B33F"
    primaryHover: "#1EA339"
    destructive: "#CE5054"
    destructiveHover: "#C14549"
    white: "#FFFFFF"
    light:
      surface: "#F5F5F5"
      textPrimary: "#111111"
      textSecondary: "#888888"
      divider: "#E2E2E2"
      controlBg: "#F3F2F1"
      controlHover: "#E9E8E7"
      controlActive: "#DFDEDD"
      controlInnerBorder: "#FFFFFF"
      controlOuterOutline: "#D1D0CF"
    dark:
      surface: "#414141"
      textPrimary: "#FFFFFF"
      textSecondary: "#C4C4C4"
      divider: "rgba(255, 255, 255, 0.1)"
      controlBg: "#606060"
      controlHover: "#6A6A6A"
      controlActive: "#545454"
      controlInnerBorder: "#FFFFFF"
      controlOuterOutline: "#555555"
  typography:
    fontFamily: "'Inter', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif"
    header:
      size: "18px"
      weight: 600
      letterSpacing: "-0.01em"
    secondaryDisplay:
      size: "22px"
      weight: 400
      lineHeight: 1.3
    primaryDisplay:
      size: "46px"
      weight: 500
      lineHeight: 1.1
      letterSpacing: "-0.025em"
    controlLabel:
      size: "24px"
      weight: 500
      lineHeight: 1
    controlSymbol:
      size: "26px"
      weight: 400
    controlCompact:
      size: "19px"
      weight: 500
      letterSpacing: "-0.02em"
  spacing:
    containerPaddingX: "20px"
    containerPaddingBottom: "28px"
    headerTop: "32px"
    displayPaddingY: "24px"
    displayPaddingX: "4px"
    dividerMarginBottom: "24px"
    gridGap: "12px"
  sizing:
    panelWidth: "304px"
    panelMinHeight: "660px"
    dividerHeight: "1px"
  radii:
    container: "40px"
    control: "50%"
  borders:
    controlInner: "1.5px solid"
    controlOuter: "1px solid"
  elevation:
    lightContainer: "0 24px 48px rgba(0, 0, 0, 0.14), 0 8px 16px rgba(0, 0, 0, 0.06)"
    darkContainer: "0 24px 48px rgba(0, 0, 0, 0.28), 0 8px 16px rgba(0, 0, 0, 0.16)"
    focusRingLight: "0 0 0 2px rgba(32, 179, 63, 0.28)"
    focusRingDark: "0 0 0 2px rgba(32, 179, 63, 0.42)"
    controlShadow: "none"
  motion:
    duration: "160ms"
    easing: "cubic-bezier(0.4, 0, 0.2, 1)"
    scaleOnPress: "none"
---

# Minimalist Flat-Tactile Design System

> **Agent Instruction:** Use this file strictly for **visual styling, theming, typography, layout proportions, and component states**. Do **not** build a side-by-side dual showcase—apply these tokens to the user's own single-app functionality and controls.

## 1. Overview
A clean, minimalist UI theme supporting both **Light Mode** and **Dark Mode**. It contrasts a softly elevated rounded app container against flat, tactile, dual-bordered controls—using crisp color shifts and hairline borders rather than drop shadows or press-compression animations.

## 2. Colors
Use accent colors sparingly to highlight primary actions, active symbols, and destructive resets.

| Token | Value | Purpose |
| :--- | :--- | :--- |
| `{colors.canvas}` | `#9BE7A4` | Optional outer viewport backdrop with subtle ambient radial light. |
| `{colors.primary}` | `#20B33F` | Primary accent: active symbols/operators and primary submit/confirm buttons. |
| `{colors.primaryHover}` | `#1EA339` | Hover state for primary accent buttons. |
| `{colors.destructive}` | `#CE5054` | Destructive/reset actions (e.g., Clear, Reset). |
| `{colors.destructiveHover}` | `#C14549` | Hover state for destructive buttons. |

### Light Theme
- **Surface:** `{colors.light.surface}` (`#F5F5F5`)
- **Primary Text:** `{colors.light.textPrimary}` (`#111111`)
- **Secondary Text:** `{colors.light.textSecondary}` (`#888888`)
- **Divider:** `{colors.light.divider}` (`#E2E2E2`)
- **Control Fill (Default):** `{colors.light.controlBg}` (`#F3F2F1`)
- **Control Fill (Hover):** `{colors.light.controlHover}` (`#E9E8E7`)
- **Control Fill (Active/Pressed):** `{colors.light.controlActive}` (`#DFDEDD`)
- **Control Inner Border:** `{colors.light.controlInnerBorder}` (`#FFFFFF`)
- **Control Outer Outline:** `{colors.light.controlOuterOutline}` (`#D1D0CF`)

### Dark Theme
- **Surface:** `{colors.dark.surface}` (`#414141`)
- **Primary Text:** `{colors.dark.textPrimary}` (`#FFFFFF`)
- **Secondary Text:** `{colors.dark.textSecondary}` (`#C4C4C4`)
- **Divider:** `{colors.dark.divider}` (`rgba(255, 255, 255, 0.1)`)
- **Control Fill (Default):** `{colors.dark.controlBg}` (`#606060`)
- **Control Fill (Hover):** `{colors.dark.controlHover}` (`#6A6A6A`)
- **Control Fill (Active/Pressed):** `{colors.dark.controlActive}` (`#545454`)
- **Control Inner Border:** `{colors.dark.controlInnerBorder}` (`#FFFFFF`)
- **Control Outer Outline:** `{colors.dark.controlOuterOutline}` (`#555555`)

## 3. Typography
Use `{typography.fontFamily}` throughout the application. Enforce `font-variant-numeric: tabular-nums` on all numeric readouts, inputs, and calculated results so digits remain vertically aligned and never jitter during updates.

- **Header Title:** `{typography.header.size}` / `{typography.header.weight}` (`600`), centered, letter-spacing `{typography.header.letterSpacing}`.
- **Secondary Display / Expression:** `{typography.secondaryDisplay.size}` / `{typography.secondaryDisplay.weight}` (`400`), right-aligned, line-height `{typography.secondaryDisplay.lineHeight}`. Highlight active symbols/operators in `{colors.primary}`.
- **Primary Display / Result:** `{typography.primaryDisplay.size}` / `{typography.primaryDisplay.weight}` (`500`), right-aligned, letter-spacing `{typography.primaryDisplay.letterSpacing}`. Auto-scale down for long values to prevent overflow (`>8 chars`: `36px`, `>11 chars`: `28px`, `>14 chars`: `22px`).
- **Standard Control Labels:** `{typography.controlLabel.size}` / `{typography.controlLabel.weight}` (`500`).
- **Symbol / Operator Labels:** `{typography.controlSymbol.size}` / `{typography.controlSymbol.weight}` (`400`).
- **Compact Utility Labels:** `{typography.controlCompact.size}` / `{typography.controlCompact.weight}` (`500`).

## 4. Layout
- **App Container:** Vertical flex column with generous rounding (`{radii.container}`), recommended width `{sizing.panelWidth}` (`304px`) on mobile/card layouts (scalable to your app's needs).
- **Padding:** `{spacing.headerTop}` top header padding, `{spacing.containerPaddingX}` horizontal padding, `{spacing.containerPaddingBottom}` bottom padding.
- **Section Separation:** Separate the display/output region from the input/control region with a `{sizing.dividerHeight}` horizontal divider and `{spacing.dividerMarginBottom}` bottom margin.
- **Control Grid:** CSS Grid with uniform `{spacing.gridGap}` (`12px`) spacing.

## 5. Elevation & Depth
Keep shadows strictly on the **outer container** while keeping all **interactive controls completely flat**:
- **Light Container Shadow:** `{elevation.lightContainer}`
- **Dark Container Shadow:** `{elevation.darkContainer}`
- **Focus Ring:** `{elevation.focusRingLight}` / `{elevation.focusRingDark}`
- **Interactive Controls:** `{elevation.controlShadow}` (`none`).

## 6. Shapes & Borders
- **Container Radius:** `{radii.container}` (`40px`).
- **Button/Control Radius:** `{radii.control}` (`50%`) for circular buttons (adapt to pill/rounded-rect if a wider control is needed).
- **Dual-Border Pattern (Key Signature):** Every button uses:
  - **Inner border:** `{borders.controlInner}` white (`#FFFFFF`).
  - **Outer outline:** `{borders.controlOuter}` grey (`#D1D0CF` light / `#555555` dark) with `outline-offset: 0px`.

## 7. Motion & Micro-interaction
- **Transition:** `{motion.duration}` (`160ms`) with `{motion.easing}` (`cubic-bezier(0.4, 0, 0.2, 1)`).
- **Press State:** `{motion.scaleOnPress}` (`none`). Do **not** scale down, bounce, or translate buttons on click/tap. Communicate interaction purely through flat background color shifts (`default` → `hover` → `active`).

## 8. Components

### Control Variants
1. **Default Control**
   - Light: `{colors.light.controlBg}` fill, `{colors.light.textPrimary}` text, white inner border, `{colors.light.controlOuterOutline}` outer outline.
   - Dark: `{colors.dark.controlBg}` fill, `{colors.dark.textPrimary}` text, white inner border, `{colors.dark.controlOuterOutline}` outer outline.
2. **Accent Text / Symbol Control**
   - Same surface and dual-border as Default Control; text/icon colored `{colors.primary}`.
3. **Destructive / Reset Control**
   - Fill: `{colors.destructive}` (hover: `{colors.destructiveHover}`), text: `{colors.white}`, white inner border, theme-matched outer outline.
4. **Primary / Confirm Control**
   - Fill: `{colors.primary}` (hover: `{colors.primaryHover}`), text: `{colors.white}`, white inner border, theme-matched outer outline.

### Display & Divider
- **Display Region:** Right-aligned numeric/text readout using `tabular-nums`, graceful truncation (`ellipsis`), and responsive font scaling.
- **Divider:** Clean `1px` horizontal line (`{colors.light.divider}` / `{colors.dark.divider}`).

## 9. Do's and Don'ts
- **Do** treat this strictly as a theme and layout system—adapt the controls and logic to fit your specific app.
- **Do** keep the dual border as a white inner border + grey outer outline (`outline-offset: 0px`).
- **Do** use `tabular-nums` for all numeric displays.
- **Don't** render two calculators side by side unless explicitly requested.
- **Don't** add drop shadows, inset shadows, or `transform: scale()` press compression to buttons.
- **Don't** add glassmorphism, heavy gradients, or decorative background patterns.
