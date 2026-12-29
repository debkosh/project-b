<script>
  // The shell's line icons: 20px on a 24px box at a 1.5px stroke, in the colour around them;
  // filled, the shape is filled with it too, as a star that is on.
  let { name, size = 20, filled = false } = $props();
  const paths = {
    back: 'M15 5l-7 7 7 7',
    forward: 'M9 5l7 7-7 7',
    reload: 'M19 12a7 7 0 1 1-2.05-4.95M19 4.5V8h-3.5',
    stop: 'M6 6l12 12M18 6L6 18',
    plus: 'M12 5v14M5 12h14',
    // A phone with a plus: Add to Home screen.
    home: 'M8 3.5h8A1.5 1.5 0 0 1 17.5 5v14a1.5 1.5 0 0 1-1.5 1.5H8A1.5 1.5 0 0 1 6.5 19V5A1.5 1.5 0 0 1 8 3.5zM12 9v6M9 12h6',
    close: 'M7 7l10 10M17 7L7 17',
    lock: 'M7.5 11V8.5a4.5 4.5 0 0 1 9 0V11M6.5 11h11v8h-11z',
    warn: 'M12 4l8.5 15h-17zM12 10v4M12 16.8h.01',
    // A wrong clock's notice (docs/cert-error-page.md).
    clock: 'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 7.5V12l3 2',
    search: 'M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zM15.5 15.5L20 20',
    globe: 'M12 20a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM4 12h16M12 4c2.2 2.2 3.2 5 3.2 8s-1 5.8-3.2 8c-2.2-2.2-3.2-5-3.2-8s1-5.8 3.2-8z',
    // Towards the field a row's address goes in: above it, or below with the bar at the foot.
    fill: 'M7 7h7M7 7v7M7 7l10 10',
    fillDown: 'M7 17h7M7 17v-7M7 17l10-10',
    settings: 'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM19.4 13.5l1.6 1.2-2 3.4-1.9-.7a7 7 0 0 1-2 1.2L14.8 21h-4l-.3-2a7 7 0 0 1-2-1.2l-1.9.7-2-3.4 1.6-1.2a7 7 0 0 1 0-2.4L4.6 9.9l2-3.4 1.9.7a7 7 0 0 1 2-1.2l.3-2h4l.3 2a7 7 0 0 1 2 1.2l1.9-.7 2 3.4-1.6 1.2a7 7 0 0 1 0 2.4z',
    workspace: 'M12 19a7 7 0 1 0 0-14 7 7 0 0 0 0 14z',
    extensions: 'M19.5 11H18V7.5A1.5 1.5 0 0 0 16.5 6H13V4.5a2 2 0 0 0-4 0V6H5.5A1.5 1.5 0 0 0 4 7.5V11h1.5a2 2 0 0 1 0 4H4v3.5A1.5 1.5 0 0 0 5.5 20H9v-1.5a2 2 0 0 1 4 0V20h3.5a1.5 1.5 0 0 0 1.5-1.5V15h1.5a2 2 0 0 0 0-4z',
    chevron: 'M10 7l5 5-5 5',
    group: 'M5 5h14v14H5zM12 9v6M9 12h6',
    // A document handed to another app.
    external: 'M10 6H5v13h13v-5M13 5h6v6M19 5l-8 8',
    update: 'M12 4v11M7.5 10.5L12 15l4.5-4.5M5 19h14',
    link: 'M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1',
    copy: 'M9 9h10v10H9zM5 15V5h10',
    paste: 'M9 5.5H6V20h12V5.5h-3M9 4h6v3.5H9z',
    edit: 'M5 19l1-4L15.5 5.5a2.1 2.1 0 0 1 3 3L9 18zM13.5 7.5l3 3',
    // A saved password's Show and Hide, as our pages draw them (ui/LineIcon.vue).
    eye: 'M2.5 12s3.5-6.5 9.5-6.5 9.5 6.5 9.5 6.5-3.5 6.5-9.5 6.5S2.5 12 2.5 12zM12 14.75a2.75 2.75 0 1 0 0-5.5 2.75 2.75 0 0 0 0 5.5z',
    eyeOff: 'M2.5 12s3.5-6.5 9.5-6.5 9.5 6.5 9.5 6.5-3.5 6.5-9.5 6.5S2.5 12 2.5 12zM12 14.75a2.75 2.75 0 1 0 0-5.5 2.75 2.75 0 0 0 0 5.5zM4.5 4.5l15 15',
    // The key of saved passwords, as Standard's address field draws it.
    key: 'M7.9 21a4.9 4.9 0 1 0 0-9.8 4.9 4.9 0 0 0 0 9.8zM11.4 12.6l9.2-9.2M16.5 7.5l2.6 2.6M19.5 4.5l2.2 2.2',
    tab: 'M4 6h16v13H4zM4 10h16',
    image: 'M4 5h16v14H4zM4 16l5-5 4 4 2-2 5 5M15.5 9.5h.01',
    download: 'M12 4v11M7.5 10.5L12 15l4.5-4.5M5 19h14',
    up: 'M6 15l6-6 6 6',
    down: 'M6 9l6 6 6-6',
    find: 'M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zM15.5 15.5L20 20',
    star: 'M12 4l2.4 5 5.4.6-4 3.7 1.1 5.3L12 16l-4.9 2.6 1.1-5.3-4-3.7 5.4-.6z',
    history: 'M12 20a8 8 0 1 0-8-8M4 7v5h5M12 8v4l3 2',
    closed: 'M9 14L4 9l5-5M4 9h10.5a5.5 5.5 0 0 1 0 11H11',
    print: 'M7 9V4h10v5M7 17H5v-7h14v7h-2M7 14h10v6H7z',
    share: 'M18 7.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM6 14.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM18 21.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM8.2 10.8l7.6-4.4M8.2 13.2l7.6 4.4',
    text: 'M5 6h14M5 12h14M5 18h9',
    folder: 'M3.5 7a1.5 1.5 0 0 1 1.5-1.5h4.5l2 2H19a1.5 1.5 0 0 1 1.5 1.5v8.5A1.5 1.5 0 0 1 19 19H5a1.5 1.5 0 0 1-1.5-1.5z',
    // A download's buttons, as media's: Pause's two bars, Resume's triangle in their place,
    // Cancel a square, as stop is (a cross is Remove on a finished one), and Retry's arrow.
    pause: 'M9 6v12M15 6v12',
    play: 'M8 5.5l10 6.5-10 6.5z',
    square: 'M7 7h10v10H7z',
    retry: 'M19 12a7 7 0 1 1-2.05-4.95M19 4.5V8h-3.5',
    // A tab's sound, and none: ui/soundPaths.js's drawings on this box.
    sound: 'M3.75 9.45h3.45L12 5.25v13.5l-4.8-4.2H3.75zM15.45 9.3a3.9 3.9 0 0 1 0 5.4M18 6.75a7.5 7.5 0 0 1 0 10.5',
    muted: 'M3.75 9.45h3.45L12 5.25v13.5l-4.8-4.2H3.75zM3.75 3.75l16.5 16.5',
    // The choice made, in a sheet of choices.
    check: 'M5 12.5l4.5 4.5L19 7.5',
    // The switcher's two views: a grid of cards, or a list of rows.
    grid: 'M5 5h5.5v5.5H5zM13.5 5H19v5.5h-5.5zM5 13.5h5.5V19H5zM13.5 13.5H19V19h-5.5z',
    list: 'M5 7h14M5 12h14M5 17h14',
    // Scan QR code (docs/passkeys.md).
    qr: 'M4 9V5a1 1 0 0 1 1-1h4M15 4h4a1 1 0 0 1 1 1v4M20 15v4a1 1 0 0 1-1 1h-4M9 20H5a1 1 0 0 1-1-1v-4M8 8h3v3H8zM14 8h2v2h-2zM8 14h2v2H8zM14 14h2v2h-2z',
    // Translate: 文A, as the desktop's address field draws it.
    desktop: 'M3.5 5h17v11h-17zM9 20h6M12 16v4',
    translate: 'M3.5 5.5h9M8 3.5v2M11 5.5c-.8 3.6-3.2 6-6.75 7.5M5.75 8.25c1.1 2.2 2.9 3.9 5.25 4.75M12.5 20.5l3.5-8.5 3.5 8.5M13.5 18h5',
  };
</script>

<svg width={size} height={size} viewBox="0 0 24 24" fill={filled ? 'currentColor' : 'none'} stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  {#if name === 'more'}
    <g fill="currentColor" stroke="none"><circle cx="12" cy="6" r="1.6" /><circle cx="12" cy="12" r="1.6" /><circle cx="12" cy="18" r="1.6" /></g>
  {:else if name === 'dots'}
    <g fill="currentColor" stroke="none"><circle cx="6" cy="12" r="1.6" /><circle cx="12" cy="12" r="1.6" /><circle cx="18" cy="12" r="1.6" /></g>
  {:else}
    <path d={paths[name]} />
  {/if}
</svg>
