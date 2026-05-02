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
      fontFamily: {
        sans: ['Inter', 'system-ui', 'sans-serif'],
        mono: ['JetBrains Mono', 'Fira Code', 'monospace'],
      },
      fontSize: {
        '2xs': '0.65rem',
      },
    },
  },
  plugins: [],
} satisfies Config
