import { Children, cloneElement, isValidElement, useId, type ReactNode } from 'react'

const caption = 'section-label block mb-1'

export function Field({ label, children }: { label: string; children: ReactNode }) {
  const id = useId()
  const items = Children.toArray(children)
  const control = items.find((child) => isValidElement(child) && ['input', 'select', 'textarea'].includes(String(child.type)))
  if (!isValidElement<{ id?: string }>(control)) {
    return <fieldset className="min-w-0"><legend className={caption}>{label}</legend>{children}</fieldset>
  }
  const controlId = control.props.id ?? id
  return (
    <div>
      <label htmlFor={controlId} className={caption}>{label}</label>
      {items.map((item) => item === control ? cloneElement(control, { id: controlId }) : item)}
    </div>
  )
}
