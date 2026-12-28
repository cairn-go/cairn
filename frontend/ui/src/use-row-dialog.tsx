import { Fragment, useState, type MouseEvent, type ReactNode, type RefObject } from "react";

/** What a dialog that a row opens gives to its `Dialog` and to its `DialogContent`. */
export interface RowDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCloseAutoFocus: (event: Event) => void;
}

type RenderDialog = (dialog: RowDialogProps) => ReactNode;

interface HeldDialog {
  /** Another one each time, for a dialog to start afresh. */
  number: number;
  render: RenderDialog;
  isOpen: boolean;
  /** The button of the row. */
  button: HTMLElement;
}

/**
 * Holds the dialog that a row of a list opens. The page shows it out of the list, for the
 * dialog to stay, with what the user has done in it, when its row goes: a search was still
 * waiting, or the list is read again. Once closed, the focus goes back to the button of
 * the row or, when it is gone, to the title of the page, which takes tabIndex -1.
 */
export function useRowDialog(title: RefObject<HTMLElement | null>) {
  const [held, setHeld] = useState<HeldDialog>();

  /** Makes the `onClick` of the button that opens this dialog. */
  function opens(render: RenderDialog) {
    return ({ currentTarget: button }: MouseEvent<HTMLElement>) => {
      setHeld((last) => ({ number: (last?.number ?? 0) + 1, render, isOpen: true, button }));
    };
  }

  const dialog = held && (
    <Fragment key={held.number}>
      {held.render({
        open: held.isOpen,
        onOpenChange: (isOpen) => {
          // A dialog closed during a save may end it once another one is open.
          setHeld((last) => (last?.number === held.number ? { ...last, isOpen } : last));
        },
        onCloseAutoFocus: (event) => {
          event.preventDefault();
          (held.button.isConnected ? held.button : title.current)?.focus();
        },
      })}
    </Fragment>
  );
  return { dialog, opens };
}
