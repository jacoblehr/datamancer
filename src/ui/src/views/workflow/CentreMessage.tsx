import { Loader2 } from 'lucide-react'
import { ErrorText } from '../../components/ErrorText'

/** Placeholder for the centre pane while data is computing or failed to compute. */
export function CentreMessage({ loading, error }: { loading: boolean; error: string | null }) {
  if (error) {
    return (
      <div className="flex h-full items-center justify-center p-6">
        <div className="max-w-md rounded-lg border border-danger/30 bg-danger/10 p-3 text-xs text-danger" role="alert">
          <p className="font-semibold">Could not compute the data at this point</p>
          <p className="mt-1 text-gray-300"><ErrorText raw={error} /></p>
          <p className="mt-2 text-gray-400">Fix or disable the failing step, or choose a different input.</p>
        </div>
      </div>
    )
  }
  return (
    <div className="flex h-full items-center justify-center gap-2 text-sm text-gray-400">
      <Loader2 size={14} className={loading ? 'animate-spin' : ''} aria-hidden /> Preparing data…
    </div>
  )
}
