declare module 'guacamole-common-js' {
    export class Client {
        constructor(tunnel: WebSocketTunnel);
        getDisplay(): Display;
        connect(data?: string): void;
        disconnect(): void;
        sendMouseState(mouseState: any): void;
        sendKeyEvent(pressed: number, keysym: number): void;
        onerror: (error: any) => void;
    }

    export class Tunnel {
        constructor();
        connect(data: string): void;
        disconnect(): void;
        receive(data: string): void;
        sendMessage(message: string): void;
        setState(state: number): void;
        state: number;
        uuid: string;
        onerror: (status: any) => void;
        onstatechange: (state: number) => void;
        oninstruction: (opcode: string, args: any[]) => void;

        static State: {
            CONNECTING: number;
            OPEN: number;
            CLOSED: number;
            UNSTABLE: number;
        };
    }

    export class WebSocketTunnel extends Tunnel {
        constructor(url: string);
    }

    export class Display {
        getElement(): HTMLElement;
    }

    export class Mouse {
        constructor(element: HTMLElement);
        onmousedown: (state: any) => void;
        onmouseup: (state: any) => void;
        onmousemove: (state: any) => void;
    }

    export class Keyboard {
        constructor(element: Document | HTMLElement);
        onkeydown: (keysym: number) => void;
        onkeyup: (keysym: number) => void;
    }

    export class Parser {
        constructor();
        receive(packet: string): void;
        oninstruction: (opcode: string, args: any[]) => void;
    }
}
