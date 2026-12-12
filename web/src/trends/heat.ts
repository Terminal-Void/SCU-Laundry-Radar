export const scale = ['#c84445', '#ed7053', '#fa9751', '#ffc05a', '#ffe66b', '#b9df92', '#71c9a0', '#30ab91', '#087c63']

// Use the unrounded ratio; 0, 1/2 and 1 each have a dedicated colour.
export function heatLevel(share: number) {
  if (share <= 0) return 0
  if (share < .5) return share < .15 ? 1 : share < .30 ? 2 : 3
  if (share === .5) return 4
  if (share < 1) return share < .70 ? 5 : share < .85 ? 6 : 7
  return 8
}

export const formatShare = new Intl.NumberFormat('zh-CN', { style: 'percent', maximumFractionDigits: 1 }).format
