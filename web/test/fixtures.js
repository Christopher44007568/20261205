// Shared policy fixture mirroring policy.DefaultPolicy on the Go side.

function ring(color, width, offset, opacity, style, contrastMin) {
  return { color, width, offset, opacity, style, contrastMin };
}

export function DefaultPolicyFactory() {
  return {
    version: 1,
    name: 'baseline',
    default: ring('#1d4ed8', 3, 2, 100, 'solid', 3),
    keyboard: ring('#1d4ed8', 3, 2, 100, 'solid', 3),
    mouse: ring('#1d4ed8', 2, 2, 80, 'solid', 3),
    touch: ring('#1d4ed8', 4, 4, 100, 'solid', 3),
    highContrast: ring('#ffffff', 3, 2, 100, 'solid', 7),
    previewOnly: false,
    updatedAt: '2026-12-05T00:00:00Z',
  };
}
