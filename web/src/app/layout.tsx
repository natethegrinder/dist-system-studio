import type { Metadata } from 'next';
import './globals.css';

export const metadata: Metadata = {
  title: 'DistSys Studio — MIT 6.5840 Interactive Learning Platform',
  description:
    'Local-first Pluralsight-inspired interactive learning platform for MIT 6.5840 Distributed Systems, Kubernetes/etcd, vLLM/SGLang, Spark, and Cloud Storage.',
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" className="dark">
      <body className="min-h-screen bg-ps-bg font-sans text-slate-100 antialiased">
        {children}
      </body>
    </html>
  );
}
