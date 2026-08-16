import Image from "next/image";

type Props = {
  size?: number;
  className?: string;
  alt?: string;
};

export function BrandMark({ size = 28, className, alt = "" }: Props) {
  return (
    <Image
      src="/brand/biblique-mark.svg"
      width={size}
      height={size}
      alt={alt}
      className={className}
      draggable={false}
      unoptimized
    />
  );
}
