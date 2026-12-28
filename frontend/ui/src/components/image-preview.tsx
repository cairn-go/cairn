import { useCallback } from "react";

interface ImagePreviewProps {
  file: File;
  className: string;
}

/** Shows an image that is not sent yet. */
export function ImagePreview({ file, className }: ImagePreviewProps) {
  // The browser keeps the file for its address until it is told that nothing shows it.
  const show = useCallback(
    (image: HTMLImageElement) => {
      const address = URL.createObjectURL(file);
      image.src = address;
      return () => {
        URL.revokeObjectURL(address);
      };
    },
    [file],
  );
  return <img ref={show} alt="" className={className} />;
}
