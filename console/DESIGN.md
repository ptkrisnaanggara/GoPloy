---
version: beta
name: GoPloy
description: Operations console for a self-hosted, multi-node deployment platform. Kibana-style analytics layout with GoPloy's own mark.
colors:
  primary: "#0b64dd"
  primary-hover: "#0a55bc"
  primary-tint: "#e8f1ff"
  on-primary: "#ffffff"
  primary-dark: "#2b6fe0"
  primary-dark-hover: "#3b7cec"
  primary-dark-tint: "#16305a"
  link: "#0b64dd"
  link-dark: "#61a2ff"
  background: "#f6f8fc"
  card: "#ffffff"
  surface: "#eef2f8"
  border: "#d9e0ea"
  border-strong: "#c3ccd9"
  foreground: "#1d2a3e"
  muted: "#5a6677"
  background-dark: "#0b1628"
  card-dark: "#111c2f"
  surface-dark: "#18253b"
  border-dark: "#26344b"
  foreground-dark: "#e3e8f2"
  muted-dark: "#98a2b3"
  success: "#00786b"
  warning: "#8a5d00"
  danger: "#bd271e"
  brand-mark: "#ff552e"
  chart-1: "#0b64dd"
  chart-2: "#54b399"
  chart-3: "#d36086"
  chart-4: "#9170b8"
  chart-5: "#ca8eae"
typography:
  page-title:
    fontFamily: Inter
    fontSize: 24px
    fontWeight: 700
    lineHeight: 32px
    letterSpacing: -0.01em
  panel-title:
    fontFamily: Inter
    fontSize: 14px
    fontWeight: 600
    lineHeight: 20px
  metric:
    fontFamily: Inter
    fontSize: 28px
    fontWeight: 600
    fontFeature: tabular-nums
  body:
    fontFamily: Inter
    fontSize: 14px
    fontWeight: 400
    lineHeight: 20px
  label:
    fontFamily: Inter
    fontSize: 12px
    fontWeight: 600
    lineHeight: 16px
  data:
    fontFamily: Iosevka
    fontSize: 12px
    fontWeight: 400
    lineHeight: 18px
rounded:
  control: 4px
  panel: 6px
  overlay: 8px
  pill: 9999px
spacing:
  xs: 4px
  sm: 8px
  md: 16px
  lg: 24px
  xl: 32px
components:
  header:
    backgroundColor: "{colors.card}"
    height: 48px
    borderBottom: "{colors.border}"
  sidebar:
    backgroundColor: "{colors.card}"
    width: 240px
    collapsedWidth: 56px
  nav-item-active:
    backgroundColor: "{colors.primary-tint}"
    textColor: "{colors.foreground}"
    iconColor: "{colors.primary}"
    rounded: "{rounded.control}"
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.on-primary}"
    rounded: "{rounded.control}"
    height: 36px
  button-secondary:
    backgroundColor: "{colors.card}"
    border: "{colors.border-strong}"
    textColor: "{colors.foreground}"
    rounded: "{rounded.control}"
  panel:
    backgroundColor: "{colors.card}"
    border: "{colors.border}"
    rounded: "{rounded.panel}"
    shadow: "0 1px 2px rgba(7, 27, 55, 0.06)"
  status-dot:
    size: 8px
    rounded: "{rounded.pill}"
---

# GoPloy Design System

## Direction

GoPloy's console follows the layout language of Kibana and the Elastic UI: a white
top bar across the full width, a light grouped side navigation, a soft blue-grey
canvas and white panels with small radii. The owner asked for this look on purpose.
GoPloy keeps its own identity through its orange mark in the header, its own copy and
its own data views; we do not copy Elastic's logo, product names or illustrations.

The console is a working tool for people who run servers. Every screen answers
"what is running where, and is it healthy", so data wins over decoration.

### Dials (antislop calibration)

- **ENERGY 1/3:** calm. One accent colour (blue), used for the primary action, the
  current nav item, links and focus. No gradients, glow or glass.
- **RHYTHM 2/3:** dense but regular. 4px base, 8px steps, panels on a 16 or 24px
  grid, tables at 13px.
- **MOTION 1/3:** state changes only (hover, dialogs, tab underline, chart easing).
  `prefers-reduced-motion` turns it off.

## Colour

Tokens live in `app/globals.css` as `--tk-*` and feed the shadcn variables.

- **Light:** canvas `#f6f8fc`, panels `#ffffff`, raised surface `#eef2f8`, lines
  `#d9e0ea` / `#c3ccd9`, text `#1d2a3e`, muted text `#5a6677`.
- **Dark:** canvas `#0b1628`, panels `#111c2f`, surface `#18253b`, lines `#26344b`,
  text `#e3e8f2`, muted `#98a2b3`.
- **Primary blue:** `#0b64dd` (hover `#0a55bc`, tint `#e8f1ff`); in dark `#2b6fe0`
  with links in `#61a2ff`.
- **Status:** success `#00786b`, warning `#8a5d00`, danger `#bd271e` (lighter tones in
  dark). Status colours never stand in for the accent.
- **Charts:** blue `#0b64dd` then the Elastic-style visual palette `#54b399`,
  `#d36086`, `#9170b8`, `#ca8eae`. The first series of a single-series chart is
  `#54b399`; a second series (TX, write) is blue.
- **Brand mark:** the GoPloy orange `#ff552e` appears only in the logo.

All text pairs meet WCAG AA, including white on both primary blues (4.72:1 in dark).

## Type

- **Inter** for everything a person reads: titles, labels, tables, buttons.
- **Iosevka** for machine values only: IPs, hashes, hostnames, timestamps, log lines,
  numbers in tables. Never below 12px.
- Scale: page title 24/32 bold; panel title 14/20 semibold; metric 28 semibold
  tabular; body 14/20; table and sidebar 13; label 12 semibold, sentence case
  (no uppercase tracking).

## Layout

- **Header (48px):** menu toggle, logo, breadcrumbs, global search (⌘K) that finds
  projects, services and nodes, theme toggle, account.
- **Sidebar (240px, 56px collapsed):** groups Platform, Infrastructure and System
  separated by a rule with a small label. The current item has the blue tint, bold
  text, a blue icon and `aria-current="page"`, and keeps the tint when collapsed.
  Documentation sits at the bottom. On phones the sidebar is replaced by the bottom
  bar.
- **Page:** content max width 1600px. Page header has the title, an optional status,
  a one-line description, actions on the right and a rule underneath.
- **Panels:** white, 1px border, 6px radius, a very soft shadow. Metric rows are
  one panel split by vertical rules, not separate floating cards.

## Shapes and depth

Radii: 4px for controls (buttons, inputs, tabs, menu items, kbd), 6px for panels,
8px for popovers and dialogs. Status dots and count badges are round. Shadows are
small and cool-toned: `xs` on panels, `md` on menus and tooltips, `2xl` on dialogs.

## Content rules

- Sentence case for titles and labels. No em dashes.
- Real data or a labelled empty state; never invented numbers.
- Every link and button goes somewhere that exists.

## Do / Don't

- Do keep one accent. Do put numbers in tabular figures. Do test light, dark,
  collapsed and phone widths.
- Don't add gradients, glow, blur or decorative blobs. Don't uppercase labels.
  Don't use the brand orange for controls. Don't use Elastic marks or names.
