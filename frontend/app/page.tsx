"use client";

import dynamic from 'next/dynamic';

const GuacamoleDisplay = dynamic(() => import('../components/GuacamoleDisplay'), {
  ssr: false,
});

export default function Home() {
  return (
    <main>
      <GuacamoleDisplay />
    </main>
  );
}
