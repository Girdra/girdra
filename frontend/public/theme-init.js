// Applies the theme before the first render to avoid a light flash; useTheme takes over. Served as
// a same-origin file: the CSP `script-src 'self'` forbids inline scripts.
try {
  var stored = localStorage.getItem('theme')
  if (
    stored === 'dark' ||
    (stored !== 'light' && matchMedia('(prefers-color-scheme: dark)').matches)
  )
    document.documentElement.classList.add('dark')
} catch (error) {}
