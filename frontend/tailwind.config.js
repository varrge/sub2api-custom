/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        // 主焦点色 - 曜石微光冰靛蓝 (Obsidian & Mist Ice-Indigo)
        primary: {
          50: '#f0f4ff',
          100: '#dfe8ff',
          200: '#c3d4ff',
          300: '#9bb7ff',
          400: '#8da8ff',
          500: '#4f6ef7',
          600: '#3b5bdb',
          700: '#314bc0',
          800: '#283d9c',
          900: '#22337d',
          950: '#141d47'
        },
        // 辅助色 - 冷雾中性灰（日间文本与浅底层级）
        accent: {
          50: '#f9fafb',
          100: '#f2f3f6',
          200: '#e4e7ec',
          300: '#cfd4dc',
          400: '#98a1b2',
          500: '#667085',
          600: '#475467',
          700: '#344054',
          800: '#1d2433',
          900: '#0f1117',
          950: '#08090c'
        },
        // 深色模式背景 - 冷调曜石层级（对齐 --surface-page / --surface-canvas / --surface-card）
        dark: {
          50: '#f3f4f6',
          100: '#e5e7eb',
          200: '#d1d5db',
          300: '#9ca3af',
          400: '#8b93a4',
          500: '#646d80',
          600: '#2a303d',
          700: '#1e232e',
          800: '#13161d',
          900: '#0e1015',
          950: '#08090c'
        }
      },
      // Semantic text contrast tokens across light Mist and dark Obsidian surfaces.
      textColor: {
        'on-primary': '#ffffff',
        primary: {
          400: 'rgb(var(--primary-text-400) / <alpha-value>)',
          500: 'rgb(var(--primary-text-500) / <alpha-value>)',
          600: 'rgb(var(--primary-text-600) / <alpha-value>)',
          700: 'rgb(var(--primary-text-700) / <alpha-value>)'
        },
        dark: {
          400: '#9ba3b4',
          500: '#7f889a'
        }
      },
      fontFamily: {
        sans: [
          'system-ui',
          '-apple-system',
          'BlinkMacSystemFont',
          'Segoe UI',
          'Roboto',
          'Helvetica Neue',
          'Arial',
          'PingFang SC',
          'Hiragino Sans GB',
          'Microsoft YaHei',
          'sans-serif'
        ],
        mono: ['ui-monospace', 'SFMono-Regular', 'Menlo', 'Monaco', 'Consolas', 'monospace']
      },
      boxShadow: {
        glass: '0 8px 30px rgba(9, 10, 15, 0.06)',
        'glass-sm': '0 4px 16px rgba(9, 10, 15, 0.04)',
        glow: '0 0 0 1px rgba(141, 168, 255, 0.16), 0 8px 24px rgba(59, 91, 219, 0.12)',
        'glow-lg': '0 0 0 1px rgba(141, 168, 255, 0.24), 0 16px 40px rgba(59, 91, 219, 0.18)',
        card: '0 1px 2px rgba(15, 23, 42, 0.03), 0 6px 20px rgba(15, 23, 42, 0.03)',
        'card-hover': '0 8px 30px rgba(15, 23, 42, 0.07)',
        'inner-glow': 'inset 0 1px 0 rgba(255, 255, 255, 0.07)'
      },
      backgroundImage: {
        'gradient-radial': 'radial-gradient(var(--tw-gradient-stops))',
        'gradient-primary': 'linear-gradient(135deg, #5c7cfa 0%, #3b5bdb 100%)',
        'gradient-dark': 'linear-gradient(135deg, #171b24 0%, #0e1015 100%)',
        'gradient-glass':
          'linear-gradient(135deg, rgba(255,255,255,0.09) 0%, rgba(255,255,255,0.03) 100%)',
        'mesh-gradient':
          'radial-gradient(at 40% 20%, rgba(141, 168, 255, 0.10) 0px, transparent 50%), radial-gradient(at 80% 0%, rgba(56, 189, 248, 0.07) 0px, transparent 50%), radial-gradient(at 0% 50%, rgba(99, 102, 241, 0.06) 0px, transparent 50%)'
      },
      animation: {
        'fade-in': 'fadeIn 0.3s ease-out',
        'slide-up': 'slideUp 0.3s ease-out',
        'slide-down': 'slideDown 0.3s ease-out',
        'slide-in-right': 'slideInRight 0.3s ease-out',
        'scale-in': 'scaleIn 0.2s ease-out',
        'pulse-slow': 'pulse 3s cubic-bezier(0.4, 0, 0.6, 1) infinite',
        shimmer: 'shimmer 2s linear infinite',
        glow: 'glow 2s ease-in-out infinite alternate'
      },
      keyframes: {
        fadeIn: {
          '0%': { opacity: '0' },
          '100%': { opacity: '1' }
        },
        slideUp: {
          '0%': { opacity: '0', transform: 'translateY(10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideDown: {
          '0%': { opacity: '0', transform: 'translateY(-10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideInRight: {
          '0%': { opacity: '0', transform: 'translateX(20px)' },
          '100%': { opacity: '1', transform: 'translateX(0)' }
        },
        scaleIn: {
          '0%': { opacity: '0', transform: 'scale(0.95)' },
          '100%': { opacity: '1', transform: 'scale(1)' }
        },
        shimmer: {
          '0%': { backgroundPosition: '-200% 0' },
          '100%': { backgroundPosition: '200% 0' }
        },
        glow: {
          '0%': { boxShadow: '0 0 20px rgba(141, 168, 255, 0.16)' },
          '100%': { boxShadow: '0 0 30px rgba(141, 168, 255, 0.28)' }
        }
      },
      backdropBlur: {
        xs: '2px'
      },
      borderRadius: {
        '4xl': '2rem'
      }
    }
  },
  plugins: []
}
