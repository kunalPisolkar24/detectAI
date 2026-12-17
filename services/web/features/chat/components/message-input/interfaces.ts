export type AttachmentButtonProps = {
  isExtracting: boolean
  disabled: boolean
  onClick: () => void
}

export type SubmitButtonProps = {
  disabled: boolean
  onClick: () => void
}

export type ModelToggleButtonProps = {
  isFlareSelected: boolean
  onToggle: () => void
}
