'use client';
import { useRouter } from 'next/navigation';
import { useEffect } from 'react';

export default function RedirectPage() {
    const router = useRouter();
    useEffect(() => {
        router.replace('/dashboard#skills-workflows');
        router.replace('/dashboard/swarm?tab=skills');
    }, [router]);
    return null;
}
