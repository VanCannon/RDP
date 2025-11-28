"use client";

import React, { useEffect, useRef, useState } from 'react';
import Guacamole from 'guacamole-common-js';
import { BinaryWebSocketTunnel } from '../utils/BinaryWebSocketTunnel';

const GuacamoleDisplay: React.FC = () => {
    const elementRef = useRef<HTMLDivElement>(null);
    const [connected, setConnected] = useState(false);

    useEffect(() => {
        if (!elementRef.current) return;

        // Calculate display parameters
        const width = window.innerWidth;
        const height = window.innerHeight;
        const dpi = 96; // Standard DPI, could use window.devicePixelRatio * 96

        // Connect to the WebSocket tunnel with params
        const tunnelUrl = `ws://localhost:8080/api/ws?width=${width}&height=${height}&dpi=${dpi}`;
        const tunnel = new BinaryWebSocketTunnel(tunnelUrl);
        const client = new Guacamole.Client(tunnel);

        // Add client display to the DOM
        const displayElement = client.getDisplay().getElement();

        // Clear previous content
        if (elementRef.current) {
            elementRef.current.innerHTML = '';
            elementRef.current.appendChild(displayElement);

            // Force z-index of canvases to ensure they are visible
            // Guacamole sets them to 0 or higher usually, but let's be sure.
            const canvases = displayElement.querySelectorAll('canvas');
            canvases.forEach((canvas: HTMLCanvasElement) => {
                canvas.style.zIndex = '10';
            });

            console.log("Display element appended:", displayElement.outerHTML);
            // @ts-ignore
            console.log("Display dimensions:", client.getDisplay().getWidth(), client.getDisplay().getHeight());
        } // Error handling
        client.onerror = (error: any) => {
            console.error('Guacamole client error:', error);
        };

        tunnel.onerror = (error: any) => {
            console.error('Guacamole tunnel error:', JSON.stringify(error));
        };



        client.onerror = (error: any) => {
            console.error('Guacamole client error:', JSON.stringify(error));
        };

        // Connect
        // The parameters are sent by the backend in the handshake, 
        // but the client needs to initiate the connection.
        // For a WebSocket tunnel, the connection is established when the tunnel is created.
        // However, we usually need to call client.connect().
        // In the standard webapp, parameters are passed to connect().
        // In our proxy, we handle the handshake on the backend, so we might just need to call connect() with empty args
        // or the backend might have already started the handshake.
        // Actually, with a custom proxy, the proxy usually expects the client to start reading/writing.

        // Connect with empty string, as the backend is handling the guacd handshake.
        console.log("Calling client.connect()...");
        client.connect("");
        console.log("Called client.connect().");

        // @ts-ignore
        client.onstatechange = (state: number) => {
            if (state === 3) { // CONNECTED
                setConnected(true);
            }
        };

        // Mouse handling
        const mouse = new Guacamole.Mouse(displayElement);
        mouse.onmousedown = mouse.onmouseup = mouse.onmousemove = (mouseState: any) => {
            // Calculate button mask
            let mask = 0;
            if (mouseState.left) mask |= 1;
            if (mouseState.middle) mask |= 2;
            if (mouseState.right) mask |= 4;
            if (mouseState.up) mask |= 8;
            if (mouseState.down) mask |= 16;

            // Send mouse instruction directly via tunnel
            // client.sendMouseState(mouseState);
            tunnel.sendInstruction("mouse", [Math.floor(mouseState.x), Math.floor(mouseState.y), mask]);
        };

        // Keyboard handling
        const keyboard = new Guacamole.Keyboard(document);
        keyboard.onkeydown = (keysym: number) => {
            // client.sendKeyEvent(1, keysym);
            tunnel.sendInstruction("key", [keysym, 1]);
        };
        keyboard.onkeyup = (keysym: number) => {
            // client.sendKeyEvent(0, keysym);
            tunnel.sendInstruction("key", [keysym, 0]);
        };

        // Resize handling
        let resizeTimeout: NodeJS.Timeout;
        const handleResize = () => {
            clearTimeout(resizeTimeout);
            resizeTimeout = setTimeout(() => {
                const width = window.innerWidth;
                const height = window.innerHeight;
                // Send size instruction to backend
                // Format: size, width, height, dpi
                tunnel.sendInstruction("size", [width, height, 96]);
                console.log("Sent resize:", width, height);
            }, 300);
        };
        window.addEventListener('resize', handleResize);

        // Cleanup
        return () => {
            window.removeEventListener('resize', handleResize);
            client.disconnect();
            // Clean up mouse and keyboard listeners
            // Guacamole.Mouse doesn't have a dispose method in older versions, but we can nullify handlers
            mouse.onmousedown = mouse.onmouseup = mouse.onmousemove = () => { };

            // Guacamole.Keyboard does have a listen method, usually we pass the element to listen to.
            // In this version, it attaches to document by default or the element passed.
            // To cleanup, we might need to remove listeners manually if the library doesn't provide a method.
            // Checking types/guacamole-common-js.d.ts might help, but for now let's assume standard behavior.
            keyboard.onkeydown = () => { };
            keyboard.onkeyup = () => { };

            if (elementRef.current && displayElement) {
                // elementRef.current.removeChild(displayElement); // This might fail if already removed
                elementRef.current.innerHTML = '';
            }
        };
    }, []);

    return (
        <div className="guacamole-container" style={{ width: '100%', height: '100vh', background: '#000' }}>
            <div ref={elementRef} />
        </div>
    );
};

export default GuacamoleDisplay;
