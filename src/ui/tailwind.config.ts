import type { Config } from 'tailwindcss'

export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        surface: {
          DEFAULT: '#101113',
          raised: '#191b1f',
          overlay: '#24272d',
          border: '#343842',
        },
        brand: {
          DEFAULT: '#2dd4bf',
          hover: '#5eead4',
          muted: '#115e59',
        },
        accent: '#f59e0b',
        success: '#22c55e',
        warning: '#f59e0b',
        danger: '#ef4444',
        info: '#38bdf8',
      },
      // Muted text: gray-500 is lightened so hints and metadata meet WCAG AA
      // (≥ 4.5:1) on every surface; gray-600/700 are not used for text
      // (enforced by src/__tests__/designTokens.test.ts).
      textColor: {
        gray: { 500: '#8f95a0' },
      },
      // System fonts: nothing to bundle, consistent with each OS.
      fontFamily: {
        sans: ['ui-sans-serif', 'system-ui', '-apple-system', '"Segoe UI"', 'Roboto', 'Ubuntu', 'Cantarell', '"Noto Sans"', 'sans-serif'],
        mono: ['ui-monospace', '"SFMono-Regular"', '"Cascadia Mono"', '"DejaVu Sans Mono"', 'Menlo', 'monospace'],
      },
      fontSize: {
        // Smallest size: badges and keyboard hints only.
        '2xs': ['0.6875rem', { lineHeight: '1rem' }],
      },
    },
  },
  plugins: [],
} satisfies Config
