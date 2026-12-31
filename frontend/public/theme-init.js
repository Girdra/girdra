// Applique le thème avant le premier rendu pour éviter un flash clair ; useTheme prend le relais.
// Servi en fichier same-origin : la CSP `script-src 'self'` interdit les scripts inline.
try {
  var stored = localStorage.getItem('theme')
  if (
    stored === 'dark' ||
    (stored !== 'light' && matchMedia('(prefers-color-scheme: dark)').matches)
  )
    document.documentElement.classList.add('dark')
} catch (error) {}
