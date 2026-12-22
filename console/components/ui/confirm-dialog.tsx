"use client"

import * as React from "react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"

export interface ConfirmAction {
  title: string
  description: React.ReactNode
  confirmLabel: string
  /** Text the user has to type before the action is enabled. */
  requireText?: string
  /** The dialog closes when this resolves and shows the message when it throws. */
  onConfirm: () => Promise<unknown> | void
}

interface ConfirmDialogProps {
  action: ConfirmAction | null
  onClose: () => void
}

export function ConfirmDialog({ action, onClose }: ConfirmDialogProps) {
  // Kept after closing so the text does not vanish during the exit animation.
  const [shown, setShown] = React.useState(action)
  const [typed, setTyped] = React.useState("")
  const [busy, setBusy] = React.useState(false)
  const [error, setError] = React.useState<string | null>(null)
  const inputId = React.useId()

  if (action && action !== shown) {
    setShown(action)
    setTyped("")
    setError(null)
  }

  const requireText = shown?.requireText?.trim()
  const ready = !requireText || typed.trim() === requireText

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!action || !ready || busy) return
    setBusy(true)
    setError(null)
    try {
      await action.onConfirm()
      onClose()
    } catch (err) {
      setError(
        err instanceof Error && err.message
          ? err.message
          : "The action failed. Try again."
      )
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog
      open={action !== null}
      onOpenChange={(open) => {
        if (!open && !busy) onClose()
      }}
    >
      <DialogContent>
        <form
          onSubmit={(event) => void handleSubmit(event)}
          className="grid gap-6"
        >
          <DialogHeader>
            <DialogTitle className="text-destructive">
              {shown?.title}
            </DialogTitle>
            <DialogDescription className="text-xs leading-relaxed wrap-anywhere">
              {shown?.description}
            </DialogDescription>
          </DialogHeader>

          {requireText && (
            <div className="space-y-1.5">
              <label htmlFor={inputId} className="block text-xs">
                Type{" "}
                <span className="font-mono font-semibold wrap-anywhere">
                  {requireText}
                </span>{" "}
                to confirm
              </label>
              <Input
                id={inputId}
                value={typed}
                onChange={(event) => setTyped(event.target.value)}
                disabled={busy}
                autoComplete="off"
                className="font-mono text-xs"
              />
            </div>
          )}

          {error && (
            <p role="alert" className="text-xs text-destructive">
              {error}
            </p>
          )}

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={busy}
              onClick={onClose}
              className="max-sm:h-11"
            >
              Cancel
            </Button>
            <Button
              type="submit"
              variant="destructive"
              size="sm"
              disabled={!ready || busy}
              className="max-sm:h-11"
            >
              {busy ? "Working..." : shown?.confirmLabel}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
