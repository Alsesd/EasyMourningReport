/** A dialog that is open while it has an item to show (an order, a request, a run…) and clears it on close. */

import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/ui/Dialog";

/** Content class of the dialogs that hold a long form. */
export const wideDialog = "max-h-[90vh] overflow-y-auto sm:max-w-xl";

export function ItemDialog<T>({
  item,
  onClose,
  title,
  className,
  children,
}: {
  item: T | null;
  onClose: () => void;
  title: React.ReactNode;
  className?: string;
  children: (item: T) => React.ReactNode;
}) {
  return (
    <Dialog open={item !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className={className}>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        {item !== null && children(item)}
      </DialogContent>
    </Dialog>
  );
}
