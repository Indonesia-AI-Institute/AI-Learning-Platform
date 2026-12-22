"use client"

import * as React from "react"

type Handler = ((event: Event) => void) | undefined

/**
 * Gives focus back to whatever opened a dialog when it closes (WCAG 2.4.3,
 * WP-13b). Radix only returns focus to its own Trigger, and most dialogs
 * here are opened by a plain button that sets `open`, so focus fell to
 * the page body. The opener is read when the dialog mounts, before Radix
 * moves focus into it. A caller's own handlers still run first and can
 * prevent this.
 */
export function useReturnFocus(onOpenAutoFocus: Handler, onCloseAutoFocus: Handler) {
  const opener = React.useRef<HTMLElement | null>(null)
  return {
    onOpenAutoFocus: (event: Event) => {
      const active = document.activeElement
      opener.current = active instanceof HTMLElement && active !== document.body ? active : null
      onOpenAutoFocus?.(event)
    },
    onCloseAutoFocus: (event: Event) => {
      onCloseAutoFocus?.(event)
      const target = opener.current
      opener.current = null
      if (event.defaultPrevented || !target?.isConnected) return
      event.preventDefault()
      target.focus()
    },
  }
}
